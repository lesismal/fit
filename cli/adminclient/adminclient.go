// Package adminclient is how fit's commands reach a running fit's Admin
// API: the -c, -timeout, -ca, -server-name, -cert, -key and -json flags they
// share, the config the address and token are read from, and the client
// that sends the requests. fit check, fit token and fit cluster use it, and
// so do the commands a module's package adds with module.RegisterCommand,
// which import it rather than package cli, so that they link only with
// their module.
package adminclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/lesismal/fit/adapter"
	"github.com/lesismal/fit/config"
)

// ConfigPaths is the -c flag: a config's files and directories, each -c
// one of them, fit.json when none is given.
type ConfigPaths []string

func (p *ConfigPaths) String() string { return strings.Join(*p, ", ") }

// Set adds a path.
func (p *ConfigPaths) Set(v string) error {
	*p = append(*p, v)
	return nil
}

// ConfigFlagUsage is the usage of a command's -c flag that reads a config,
// with a %s for what the command does with it, as "check".
const ConfigFlagUsage = "a config file, or a directory of them, to %s; give -c again for more, which are merged (fit.json when none is given). " +
	"A file is fit's .conf format, YAML (.yaml, .yml) or JSON (comments and trailing commas allowed); " +
	"a directory's are those, in its subdirectories too; an nginx config or a Caddyfile is converted with fit adapt -from first"

// OrDefault returns the paths given, or fit.json.
func (p ConfigPaths) OrDefault() []string {
	if len(p) == 0 {
		return []string{"fit.json"}
	}
	return p
}

// LoadSet reads and adapts the config paths name, merged.
func LoadSet(paths []string) (*adapter.Set, []adapter.Source, error) {
	srcs, err := adapter.ReadSources(paths)
	if err != nil {
		return nil, nil, err
	}
	set, err := adapter.AdaptSet(srcs)
	if err != nil {
		return nil, nil, err
	}
	return set, srcs, nil
}

// PrintConfigError prints why the config in file could not be loaded or
// compiled: each error with its position, in the file it names or in file,
// or why the file could not be read.
func PrintConfigError(stderr io.Writer, cmd, file string, err error) {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		fmt.Fprintf(stderr, "%s: %v\n", cmd, err)
		return
	}
	for _, e := range config.AsErrors(err) {
		if e.File != "" {
			fmt.Fprintln(stderr, e)
			continue
		}
		sep := ":"
		if e.Line == 0 {
			sep = ": "
		}
		fmt.Fprintf(stderr, "%s%s%s\n", file, sep, e)
	}
}

// AdminOf returns what of data's admin, a config as native JSON, a client
// reaches the Admin API with: the address the Admin API listens on, the
// token file its requests carry a token from, and its TLS files.
func AdminOf(data []byte) (config.Admin, error) {
	// Only the address, the token file and the TLS files are read: the rest
	// of admin has fields whose JSON is fit's own (console durations and the
	// like), which plain encoding/json does not read, and a client has no
	// use for them.
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return config.Admin{}, errors.New("the config is not a JSON object")
		}
		return config.Admin{}, fmt.Errorf("the body is not JSON: %w", err)
	}
	adminJSON, ok := root["admin"]
	if !ok {
		return config.Admin{}, errors.New("the config sets no admin: fit check reaches a running fit through its Admin API")
	}
	var a struct {
		Address      string `json:"address"`
		TokenFile    string `json:"token_file"`
		CertFile     string `json:"cert_file"`
		KeyFile      string `json:"key_file"`
		ClientCAFile string `json:"client_ca_file"`
	}
	if err := json.Unmarshal(adminJSON, &a); err != nil {
		return config.Admin{}, fmt.Errorf("admin: %w", err)
	}
	return config.Admin{Address: a.Address, TokenFile: a.TokenFile, CertFile: a.CertFile, KeyFile: a.KeyFile, ClientCAFile: a.ClientCAFile}, nil
}

// TLS is how a client verifies an Admin API served over TLS, and the
// certificate it presents to one that asks for it: the -ca, -server-name,
// -cert and -key flags.
type TLS struct {
	CA, ServerName, Cert, Key string
}

// Set says whether any of the flags is given.
func (o TLS) Set() bool { return o != TLS{} }

// config returns the TLS config a client reaches a's Admin API with, over
// TLS 1.2 or later: the server's certificate is verified with the CAs of
// o.CA or, without it, the system's and the certificates of a's own
// cert_file, when the client can read it, as on the host fit runs on; for
// o.ServerName or, without it, the address's host, localhost when that is
// unspecified, as in ":2019" or "0.0.0.0:2019".
func (o TLS) config(a config.Admin, host string) (*tls.Config, error) {
	tc := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: o.ServerName}
	if tc.ServerName == "" {
		tc.ServerName = strings.Trim(host, "[]")
		if ip, err := netip.ParseAddr(tc.ServerName); tc.ServerName == "" || err == nil && ip.IsUnspecified() {
			tc.ServerName = "localhost"
		}
	}
	if o.CA != "" {
		data, err := os.ReadFile(o.CA)
		if err != nil {
			return nil, fmt.Errorf("-ca: %w", err)
		}
		tc.RootCAs = x509.NewCertPool()
		if !tc.RootCAs.AppendCertsFromPEM(data) {
			return nil, fmt.Errorf("-ca %s: no PEM certificate found", o.CA)
		}
	} else if data, err := os.ReadFile(a.CertFile); err == nil {
		// The certificate fit serves, trusted as it is: verified against
		// itself, for the name asked for.
		if tc.RootCAs, err = x509.SystemCertPool(); err != nil {
			tc.RootCAs = x509.NewCertPool()
		}
		tc.RootCAs.AppendCertsFromPEM(data)
	}
	if (o.Cert == "") != (o.Key == "") {
		return nil, errors.New("-cert and -key go together")
	}
	if o.Cert != "" {
		cert, err := tls.LoadX509KeyPair(o.Cert, o.Key)
		if err != nil {
			return nil, fmt.Errorf("-cert and -key: %w", err)
		}
		tc.Certificates = []tls.Certificate{cert}
	} else if a.ClientCAFile != "" {
		return nil, errors.New("admin.client_ca_file asks for a client certificate: give it with -cert and -key")
	}
	return tc, nil
}

// MaxBytes bounds an answer a client reads.
const MaxBytes = 64 << 20

// Client is the Admin API a command talks to: its base URL, the client
// that reaches it and the token every request carries.
type Client struct {
	client  *http.Client
	baseURL string
	token   string
}

// New returns the client a command reaches a's Admin API with: HTTP over
// TCP, or HTTPS, verified as o says, when admin sets cert_file; or, for an
// address under config.AdminUnixPrefix, plain HTTP over the Unix socket it
// names.
func New(a config.Admin, o TLS, timeout time.Duration) (*Client, error) {
	api := &Client{client: &http.Client{Timeout: timeout}}
	network, address := a.Network()
	if o.Set() && (network == "unix" || !a.TLS()) {
		return nil, errors.New("-ca, -server-name, -cert and -key are for an Admin API served over TLS, and admin sets no cert_file")
	}
	if a.TokenFile != "" {
		data, err := os.ReadFile(a.TokenFile)
		if err != nil {
			return nil, fmt.Errorf("admin.token_file: %w", err)
		}
		api.token = strings.TrimSpace(string(data))
		if api.token == "" {
			return nil, fmt.Errorf("admin.token_file %s is empty", a.TokenFile)
		}
	}
	if network != "unix" {
		host, port, _ := net.SplitHostPort(address)
		if ip, err := netip.ParseAddr(host); host == "" || err == nil && ip.IsUnspecified() {
			// Every address, as ":2019": reached on loopback, as not every
			// system dials an unspecified address.
			loopback := "127.0.0.1"
			if err == nil && ip.Is6() {
				loopback = "::1"
			}
			address = net.JoinHostPort(loopback, port)
		}
		if !a.TLS() {
			api.baseURL = "http://" + address
			return api, nil
		}
		tc, err := o.config(a, host)
		if err != nil {
			return nil, err
		}
		api.baseURL = "https://" + address
		api.client.Transport = &http.Transport{
			TLSClientConfig:     tc,
			TLSHandshakeTimeout: timeout,
			MaxIdleConns:        1,
		}
		return api, nil
	}
	api.baseURL = "http://unix"
	api.client.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", address)
	}}
	return api, nil
}

// BaseURL is where the client sends its requests: http://host:port,
// https://host:port, or http://unix for a Unix socket.
func (api *Client) BaseURL() string { return api.baseURL }

// HTTPClient is the client the requests go through, with the Admin API's
// TLS or Unix socket set up.
func (api *Client) HTTPClient() *http.Client { return api.client }

// Token is the token every request carries, "" when admin asks for none.
func (api *Client) Token() string { return api.token }

// Close lets go of the connections the client kept.
func (api *Client) Close() {
	if transport, ok := api.client.Transport.(*http.Transport); ok {
		transport.CloseIdleConnections()
	}
}

// Refused returns the error the Admin API answered a request with.
func (api *Client) Refused(status int, body []byte) error {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return fmt.Errorf("the Admin API answered %d: %s", status, e.Error)
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(status)
	}
	return fmt.Errorf("the Admin API answered %d: %s", status, msg)
}

// Do sends a request with a JSON body, or none, to the Admin API, with
// If-Match when ifMatch is not "", and returns the body of its answer,
// whatever its status.
func (api *Client) Do(method, path string, body []byte, ifMatch string) ([]byte, int, error) {
	h := http.Header{}
	if body != nil {
		h.Set("Content-Type", "application/json")
	}
	if ifMatch != "" {
		h.Set("If-Match", ifMatch)
	}
	data, status, err := api.request(method, path, body, h)
	if err != nil && errors.As(err, new(*tls.CertificateVerificationError)) {
		err = fmt.Errorf("%w: give the CA the Admin API's certificate chains to with -ca, or the name it is for with -server-name", err)
	}
	return data, status, err
}

// Send sends a request with body of contentType to the Admin API and
// returns its answer's body, whatever its status.
func (api *Client) Send(method, path string, body []byte, contentType string) ([]byte, int, error) {
	h := http.Header{}
	if body != nil {
		h.Set("Content-Type", contentType)
	}
	return api.request(method, path, body, h)
}

func (api *Client) request(method, path string, body []byte, h http.Header) ([]byte, int, error) {
	var in io.Reader
	if body != nil {
		in = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, api.baseURL+path, in)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range h {
		req.Header[k] = v
	}
	if api.token != "" {
		req.Header.Set("Authorization", "Bearer "+api.token)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("reading the Admin API's answer: %w", err)
	}
	if int64(len(data)) > MaxBytes {
		return nil, 0, fmt.Errorf("the Admin API's answer is larger than %d bytes", MaxBytes)
	}
	return data, resp.StatusCode, nil
}

// Flags are the flags every command that reaches the Admin API takes: -c,
// -timeout, -ca, -server-name, -cert and -key, and -json.
type Flags struct {
	Paths   ConfigPaths
	Timeout *time.Duration
	TLS     TLS
	JSON    *bool
}

// AddFlags adds the flags to fs, for the command cmd ("fit bt"), with
// timeout as -timeout's default.
func AddFlags(fs *flag.FlagSet, cmd string, timeout time.Duration) *Flags {
	f := &Flags{}
	fs.Var(&f.Paths, "c", "the bootstrap config file, or a directory of them, fit was started with, whose admin says where its Admin API is (fit.json when none is given); give -c again for more, which are merged")
	f.Timeout = fs.Duration("timeout", timeout, "how long "+cmd+" waits for the Admin API")
	fs.StringVar(&f.TLS.CA, "ca", "", "with admin.cert_file, a PEM file with the CAs the Admin API's certificate is verified with")
	fs.StringVar(&f.TLS.ServerName, "server-name", "", "with admin.cert_file, the name the Admin API's certificate is verified for")
	fs.StringVar(&f.TLS.Cert, "cert", "", "with admin.client_ca_file, a PEM file with the client certificate "+cmd+" presents")
	fs.StringVar(&f.TLS.Key, "key", "", "the private key of -cert")
	f.JSON = fs.Bool("json", false, "print the Admin API's answer as JSON")
	return f
}

// Connect reaches the Admin API the bootstrap config names, printing why
// to stderr, as cmd's, when it cannot.
func (f *Flags) Connect(stderr io.Writer, cmd string) (*Client, bool) {
	paths := f.Paths.OrDefault()
	set, _, err := LoadSet(paths)
	if err != nil {
		PrintConfigError(stderr, cmd, strings.Join(paths, ", "), err)
		return nil, false
	}
	a, err := AdminOf(set.JSON)
	if err == nil {
		var api *Client
		if api, err = New(a, f.TLS, *f.Timeout); err == nil {
			return api, true
		}
	}
	fmt.Fprintf(stderr, "%s: %s\n", cmd, strings.ReplaceAll(err.Error(), "fit check", cmd))
	return nil, false
}

// ParseArgs parses args with fs, flags and arguments mixed, and returns the
// arguments.
func ParseArgs(fs *flag.FlagSet, args []string) ([]string, bool) {
	var names []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			return nil, false
		}
		if fs.NArg() == 0 {
			return names, true
		}
		names = append(names, fs.Arg(0))
		rest = fs.Args()[1:]
	}
}
