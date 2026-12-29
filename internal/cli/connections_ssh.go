package cli

import (
	"errors"
	"strconv"

	"github.com/LuisFWS/dbsnap-cli/internal/config"
	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/LuisFWS/dbsnap-cli/internal/ui"
	"github.com/spf13/cobra"
)

type connectionSSHOptions struct {
	SSH     connection.SSHConfig
	Disable bool
}

func addSSHFlags(command *cobra.Command, options *connectionSSHOptions, editing bool) {
	command.Flags().StringVar(&options.SSH.Host, "ssh-host", "", "SSH hostname, IP, or ~/.ssh/config alias (enables tunneling)")
	command.Flags().IntVar(&options.SSH.Port, "ssh-port", 0, "SSH port (default: ~/.ssh/config or 22)")
	command.Flags().StringVar(&options.SSH.User, "ssh-user", "", "SSH user (default: ~/.ssh/config or current user)")
	command.Flags().StringVar(&options.SSH.IdentityFile, "ssh-key", "", "SSH identity file (default: SSH config/agent, including 1Password)")
	command.Flags().StringVar(&options.SSH.InternalHost, "ssh-internal-host", "", "internal database host reachable from the SSH server (default: database URL host)")
	command.Flags().BoolVar(&options.SSH.Docker, "ssh-docker", false, "treat the database host as a Docker service or container name on the SSH server (Dokploy)")
	if editing {
		command.Flags().BoolVar(&options.Disable, "no-ssh", false, "remove the SSH tunnel configuration")
	}
	command.PreRunE = func(cmd *cobra.Command, _ []string) error {
		for _, flag := range []string{"ssh-host", "ssh-port", "ssh-user", "ssh-key", "ssh-internal-host", "ssh-docker"} {
			if cmd.Flags().Changed(flag) && options.SSH.Host == "" {
				return errors.New("--ssh-host is required when specifying SSH settings")
			}
		}
		if cmd.Flags().Changed("ssh-port") && options.SSH.Port == 0 {
			return errors.New("SSH port must be between 1 and 65535")
		}
		return nil
	}
}

func applyConnectionSSH(profile config.ConnectionProfile, options connectionSSHOptions) (config.ConnectionProfile, error) {
	configured := options.SSH != (connection.SSHConfig{})
	if options.Disable && configured {
		return profile, errors.New("--no-ssh cannot be combined with SSH settings")
	}
	if options.Disable {
		profile.SSH = nil
	} else if configured {
		if err := options.SSH.Validate(); err != nil {
			return profile, err
		}
		profile.SSH = &options.SSH
	}
	return profile, nil
}

func (runtime *Runtime) promptConnectionSSH(editing bool) (connectionSSHOptions, error) {
	choices := []ui.Choice{
		{Label: "Direct connection", Value: "direct"},
		{Label: "SSH tunnel (key or agent)", Value: "ssh"},
		{Label: "SSH tunnel to a Docker database (Dokploy)", Value: "ssh-docker"},
	}
	if editing {
		choices = append([]ui.Choice{{Label: "Keep current transport", Value: "keep"}}, choices...)
	}
	choices = append(choices, ui.Choice{Label: "← Back", Value: interactiveBack})
	selected, err := runtime.choose("Connection transport", choices)
	if err != nil {
		return connectionSSHOptions{}, err
	}
	if selected == interactiveBack {
		return connectionSSHOptions{}, errInteractivePrevious
	}
	options := connectionSSHOptions{Disable: selected == "direct"}
	if selected != "ssh" && selected != "ssh-docker" {
		return options, nil
	}
	options.SSH.Docker = selected == "ssh-docker"
	if options.SSH.Host, err = runtime.promptUI("SSH host or ~/.ssh/config alias"); err != nil {
		return options, err
	}
	if options.SSH.User, err = runtime.promptUI("SSH user (empty: SSH config/current user)"); err != nil {
		return options, err
	}
	port, err := runtime.promptUI("SSH port (empty: SSH config/22)")
	if err != nil {
		return options, err
	}
	if port != "" {
		options.SSH.Port, err = strconv.Atoi(port)
		if err != nil || options.SSH.Port == 0 {
			return options, errors.New("SSH port must be between 1 and 65535")
		}
	}
	if options.SSH.IdentityFile, err = runtime.promptUI("SSH identity file (empty: SSH config/agent, including 1Password)"); err != nil {
		return options, err
	}
	if options.SSH.InternalHost, err = runtime.promptUI("Host interno do banco (vazio: host da URL)"); err != nil {
		return options, err
	}
	return options, options.SSH.Validate()
}

func (options connectionSSHOptions) arguments(editing bool) []string {
	if options.Disable && editing {
		return []string{"--no-ssh"}
	}
	if options.SSH.Host == "" {
		return nil
	}
	args := []string{"--ssh-host", options.SSH.Host}
	if options.SSH.User != "" {
		args = append(args, "--ssh-user", options.SSH.User)
	}
	if options.SSH.Port != 0 {
		args = append(args, "--ssh-port", strconv.Itoa(options.SSH.Port))
	}
	if options.SSH.IdentityFile != "" {
		args = append(args, "--ssh-key", options.SSH.IdentityFile)
	}
	if options.SSH.InternalHost != "" {
		args = append(args, "--ssh-internal-host", options.SSH.InternalHost)
	}
	if options.SSH.Docker {
		args = append(args, "--ssh-docker")
	}
	return args
}
