package java

import "encoding/xml"

type mavenSettings struct {
	XMLName  xml.Name          `xml:"settings"`
	Local    string            `xml:"localRepository"`
	Offline  *bool             `xml:"offline"`
	Active   []string          `xml:"activeProfiles>activeProfile"`
	Profiles []settingsProfile `xml:"profiles>profile"`
	Mirrors  []settingsMirror  `xml:"mirrors>mirror"`
	Servers  []settingsServer  `xml:"servers>server"`
	Proxies  []settingsProxy   `xml:"proxies>proxy"`
}

type settingsProfile struct {
	ID           string             `xml:"id"`
	Activation   Activation         `xml:"activation"`
	Properties   settingsProperties `xml:"properties"`
	Repositories []Repository       `xml:"repositories>repository"`
}

type settingsProperties map[string]string

func (properties *settingsProperties) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	var container struct {
		Values []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	}
	if err := decoder.DecodeElement(&container, &start); err != nil {
		return err
	}
	*properties = settingsProperties{}
	for _, value := range container.Values {
		(*properties)[value.XMLName.Local] = value.Value
	}
	return nil
}

type settingsMirror struct {
	ID       string `xml:"id"`
	URL      string `xml:"url"`
	MirrorOf string `xml:"mirrorOf"`
	Blocked  bool   `xml:"blocked"`
}

type settingsServer struct {
	ID         string `xml:"id"`
	Username   string `xml:"username"`
	Password   string `xml:"password"`
	PrivateKey string `xml:"privateKey"`
}

type settingsProxy struct {
	ID       string `xml:"id"`
	Active   *bool  `xml:"active"`
	Protocol string `xml:"protocol"`
	Host     string `xml:"host"`
	Port     int    `xml:"-"`
	RawPort  string `xml:"port"`
	Username string `xml:"username"`
	Password string `xml:"password"`
	NonProxy string `xml:"nonProxyHosts"`
}

func mergeSettings(global, user mavenSettings) mavenSettings {
	merged := user
	if merged.Local == "" {
		merged.Local = global.Local
	}
	if merged.Offline == nil {
		merged.Offline = global.Offline
	}
	merged.Active = mergeSettingsItems(user.Active, global.Active, func(id string) string { return id })
	merged.Profiles = mergeSettingsItems(user.Profiles, global.Profiles, func(p settingsProfile) string { return p.ID })
	merged.Mirrors = mergeSettingsItems(user.Mirrors, global.Mirrors, func(m settingsMirror) string { return m.ID })
	merged.Servers = mergeSettingsItems(user.Servers, global.Servers, func(s settingsServer) string { return s.ID })
	merged.Proxies = mergeSettingsItems(user.Proxies, global.Proxies, func(p settingsProxy) string { return p.ID })
	return merged
}

func mergeSettingsItems[T any](dominant, fallback []T, key func(T) string) []T {
	seen := map[string]bool{}
	var merged []T
	for _, values := range [][]T{dominant, fallback} {
		for _, value := range values {
			id := key(value)
			if !seen[id] {
				seen[id] = true
				merged = append(merged, value)
			}
		}
	}
	return merged
}
