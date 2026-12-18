package tr064

// ReadAllowed is deliberately closed over exact service types and actions.
// Unknown Get* names and all actions with side effects are denied.
// Source: https://fritz.com/en/pages/interfaces (DeviceInfo, Hosts,
// WLANConfiguration, LAN Ethernet Interface Config, LANHostConfigManagement, Speedtest).
func ReadAllowed(service, action string) bool {
	switch service {
	case "urn:dslforum-org:service:DeviceInfo:1":
		return action == "GetInfo" || action == "GetSecurityPort" || action == "GetDeviceLog"
	case "urn:dslforum-org:service:Hosts:1":
		return action == "X_AVM-DE_GetMeshListPath" || action == "GetHostNumberOfEntries" || action == "X_AVM-DE_GetHostListPath"
	case "urn:dslforum-org:service:WLANConfiguration:1", "urn:dslforum-org:service:WLANConfiguration:2", "urn:dslforum-org:service:WLANConfiguration:3":
		return action == "GetInfo" || action == "GetStatistics" || action == "GetTotalAssociations"
	case "urn:dslforum-org:service:LANHostConfigManagement:1":
		return action == "GetInfo"
	case "urn:dslforum-org:service:LANEthernetInterfaceConfig:1":
		return action == "GetInfo" || action == "GetStatistics"
	case "urn:dslforum-org:service:X_AVM-DE_Speedtest:1":
		return action == "GetInfo" || action == "GetStatistics"
	default:
		return false
	}
}
