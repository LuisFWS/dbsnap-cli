package database

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/LuisFWS/dbsnap-cli/internal/connection"
	"github.com/stretchr/testify/require"
)

func TestPostgresTLSRejectsDowngradeAndVerifiesTunnelIdentity(t *testing.T) {
	psql, _ := exec.LookPath("psql")
	if psql == "" {
		for _, directory := range postgresCandidateDirectories(nil) {
			if psql = clientExecutable(directory, "psql"); psql != "" {
				break
			}
		}
	}
	if psql == "" {
		t.Skip("psql is required for the local PostgreSQL TLS integration test")
	}
	for _, name := range postgresURLEnvironment {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	t.Setenv("PGGSSENCMODE", "disable")
	t.Setenv("PGSERVICE", "")
	require.NoError(t, os.Unsetenv("PGSERVICE"))
	t.Setenv("PGHOSTADDR", "")
	require.NoError(t, os.Unsetenv("PGHOSTADDR"))
	t.Setenv("PGPASSFILE", os.DevNull)
	certificate, root := postgresTestCertificate(t)
	_, untrustedRoot := postgresTestCertificate(t)
	for _, test := range []struct {
		name, mode, identity, root string
		tls, authenticated         bool
	}{
		{name: "require refuses plaintext", mode: "require"},
		{name: "verify-full refuses plaintext", mode: "verify-full", root: root},
		{name: "require accepts TLS", mode: "require", root: root, tls: true, authenticated: true},
		{name: "tunnel verifies original identity", mode: "verify-full", identity: "database.example.com", root: root, tls: true, authenticated: true},
		{name: "tunnel rejects wrong identity", mode: "verify-full", identity: "wrong.example.com", root: root, tls: true},
		{name: "verify-ca rejects untrusted certificate", mode: "verify-ca", root: untrustedRoot, tls: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			require.NoError(t, err)
			defer listener.Close()
			finished := make(chan postgresTestPeerResult, 1)
			go func() {
				peer, err := listener.Accept()
				if err != nil {
					finished <- postgresTestPeerResult{}
					return
				}
				defer peer.Close()
				peer.SetDeadline(time.Now().Add(5 * time.Second))
				finished <- postgresTestPeer(peer, certificate, test.tls)
			}()
			parameters := url.Values{"sslmode": {test.mode}, "connect_timeout": {"3"}}
			if test.root != "" {
				parameters.Set("sslrootcert", test.root)
			}
			value := connection.Connection{
				Driver: connection.DriverPostgres, Host: "127.0.0.1",
				Port: strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), OriginalHost: test.identity,
				Database: "audit", Username: "probe", Password: "synthetic-tls-canary", URLParams: parameters.Encode(),
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err = QueryPostgresServerVersion(ctx, value, []PostgresToolchain{{Psql: psql}})
			require.Error(t, err, "the fake peer stops after authentication and never executes SQL")
			require.NotContains(t, err.Error(), "synthetic-tls-canary")
			listener.Close()
			result := <-finished
			require.True(t, result.requestedTLS)
			require.Equal(t, test.authenticated, result.receivedPassword)
			if result.receivedPassword {
				require.True(t, result.encrypted, "no password may reach the fake peer without TLS")
			}
		})
	}
}

type postgresTestPeerResult struct {
	requestedTLS, encrypted, receivedPassword bool
}

// Only negotiate transport and request a synthetic password; no database or SQL.
func postgresTestPeer(peer net.Conn, certificate tls.Certificate, enableTLS bool) (result postgresTestPeerResult) {
	for {
		var size uint32
		if binary.Read(peer, binary.BigEndian, &size) != nil || size < 8 || size > 65536 {
			return
		}
		packet := make([]byte, size-4)
		if _, err := io.ReadFull(peer, packet); err != nil {
			return
		}
		switch binary.BigEndian.Uint32(packet[:4]) {
		case 80877103: // PostgreSQL SSLRequest
			result.requestedTLS = true
			if !enableTLS {
				peer.Write([]byte{'N'})
				continue
			}
			peer.Write([]byte{'S'})
			secure := tls.Server(peer, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
			if err := secure.Handshake(); err != nil {
				return
			}
			peer = secure
			result.encrypted = true
			continue
		case 80877104: // GSSENCRequest
			peer.Write([]byte{'N'})
			continue
		}
		break
	}
	peer.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 3}) // AuthenticationCleartextPassword
	var kind [1]byte
	if _, err := io.ReadFull(peer, kind[:]); err != nil || kind[0] != 'p' {
		return
	}
	var size uint32
	if binary.Read(peer, binary.BigEndian, &size) != nil || size < 4 || size > 1024 {
		return
	}
	password := make([]byte, size-4)
	_, err := io.ReadFull(peer, password)
	result.receivedPassword = err == nil && string(password) == "synthetic-tls-canary\x00"
	return
}

func postgresTestCertificate(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "database.example.com"},
		DNSNames: []string{"database.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	root := filepath.Join(t.TempDir(), "root.pem")
	require.NoError(t, os.WriteFile(root, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, root
}
