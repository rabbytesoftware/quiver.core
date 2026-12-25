package models

type Claimant interface {
	Places(
		l Layout,
	) []string
	Claimed(
		l Layout,
		claim Claim,
	) ([]string, error)
}
