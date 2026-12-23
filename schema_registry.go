package custd

func newSchemaRegistryClient(client *CustdClient) *SchemaRegistryClient {
	return &SchemaRegistryClient{registry: newParserClient(client)}
}
