package custd

// NewPreparedDataClient builds the prepared-data client over an admin client.
func NewPreparedDataClient(admin *AdminClient) *PreparedDataClient {
	return &PreparedDataClient{admin: admin}
}
