package netbridge

type PortRequest struct {
	Name      string
	Protocol  Protocol
	Preferred int
	Chosen    int
}
