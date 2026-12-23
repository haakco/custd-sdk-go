package custd

type ProvisioningClient struct {
	DataSpaces   *DataSpaceProvisioningClient
	Producers    *ProducerProvisioningClient
	Reservations *ProducerReservationsClient
	client       *CustdClient
}

func newProvisioningClient(client *CustdClient) *ProvisioningClient {
	provisioning := &ProvisioningClient{client: client}
	provisioning.DataSpaces = &DataSpaceProvisioningClient{provisioning: provisioning}
	provisioning.Producers = &ProducerProvisioningClient{provisioning: provisioning}
	provisioning.Reservations = &ProducerReservationsClient{provisioning: provisioning}
	return provisioning
}
