package platform

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Mode     string
	Addr     string
	Database *pgxpool.Config
}

func ParseConfig(args []string, databaseURL, addr string) (Config, error) {
	if len(args) != 1 || (args[0] != "api" && args[0] != "worker" && args[0] != "all") {
		return Config{}, errors.New("usage: charlotte api|worker|all|version")
	}
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, port, err := net.SplitHostPort(addr)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || n == 0 || strings.ContainsAny(host, " \t\n\r/") {
		return Config{}, errors.New("invalid CHARLOTTE_ADDR: expected host:port")
	}
	// Never propagate parse errors containing connection credentials.
	invalidURL := errors.New("invalid CHARLOTTE_DATABASE_URL: expected PostgreSQL URL")
	u, err := url.Parse(databaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || u.Fragment != "" {
		return Config{}, invalidURL
	}
	db, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return Config{}, invalidURL
	}
	return Config{Mode: args[0], Addr: addr, Database: db}, nil
}

// ReadPassword takes the password from a file, so one secret can serve the
// database, its migrations and this service. An empty path changes nothing.
func (c Config) ReadPassword(path string) error {
	if path == "" {
		return nil
	}
	body, err := os.ReadFile(path)
	password := strings.TrimRight(string(body), "\r\n")
	if err != nil || password == "" {
		return errors.New("cannot read CHARLOTTE_DATABASE_PASSWORD_FILE")
	}
	c.Database.ConnConfig.Password = password
	return nil
}
