package models

type RegisteredNetwork string

const (
	NetworkEthSepolia  RegisteredNetwork = "eth-sepolia"
	NetworkBaseSepolia RegisteredNetwork = "base-sepolia"
)

func (r RegisteredNetwork) IsValid() bool {
	return r == NetworkEthSepolia || r == NetworkBaseSepolia
}

var DefaultUSDCAddresses = map[RegisteredNetwork]string{
	NetworkEthSepolia:  "0x1c7D4B196Cb0C7B01d743Fbc6116a902379C7238",
	NetworkBaseSepolia: "0x036cbd53842c5426634e7929541ec2318f3dcf7e",
}
