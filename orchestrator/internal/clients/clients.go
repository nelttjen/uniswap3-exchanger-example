package clients

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	checkerpb "orchestrator/internal/proto/checker"
	signerpb "orchestrator/internal/proto/signer"
	submitterpb "orchestrator/internal/proto/submitter"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// Set holds every downstream gRPC client the pipeline talks to, all dialed
// with the orchestrator's mTLS identity (CN=orchestrator opens the doors of
// signer and submitter).
type Set struct {
	creds credentials.TransportCredentials

	Checkers  map[string]checkerpb.CheckServiceClient // name -> client
	Signers   map[string]signerpb.SignerServiceClient // address -> client
	Submitter submitterpb.SubmitterServiceClient
}

func NewSet(certCrt, certKey, caPem string) (*Set, error) {
	cert, err := tls.LoadX509KeyPair(certCrt, certKey)
	if err != nil {
		return nil, fmt.Errorf("load keypair: %w", err)
	}
	caPool := x509.NewCertPool()
	caPEM, err := os.ReadFile(caPem)
	if err != nil {
		return nil, fmt.Errorf("read ca: %w", err)
	}
	caPool.AppendCertsFromPEM(caPEM)

	return &Set{
		creds: credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{cert},
			RootCAs:      caPool,
		}),
		Checkers: make(map[string]checkerpb.CheckServiceClient),
		Signers:  make(map[string]signerpb.SignerServiceClient),
	}, nil
}

func (s *Set) dial(address string) (*grpc.ClientConn, error) {
	return grpc.NewClient(address, grpc.WithTransportCredentials(s.creds))
}

func (s *Set) AddChecker(name, address string) error {
	conn, err := s.dial(address)
	if err != nil {
		return fmt.Errorf("dial checker %s: %w", name, err)
	}
	s.Checkers[name] = checkerpb.NewCheckServiceClient(conn)
	return nil
}

func (s *Set) AddSigner(address string) error {
	if _, ok := s.Signers[address]; ok {
		return nil
	}
	conn, err := s.dial(address)
	if err != nil {
		return fmt.Errorf("dial signer %s: %w", address, err)
	}
	s.Signers[address] = signerpb.NewSignerServiceClient(conn)
	return nil
}

func (s *Set) SetSubmitter(address string) error {
	conn, err := s.dial(address)
	if err != nil {
		return fmt.Errorf("dial submitter: %w", err)
	}
	s.Submitter = submitterpb.NewSubmitterServiceClient(conn)
	return nil
}
