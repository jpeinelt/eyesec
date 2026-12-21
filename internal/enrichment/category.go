package enrichment

import (
	"fmt"
	"strings"
)

var categoryMapping = map[string]string{
	// Canonical values
	"contentinjection":                 "contentinjection",
	"drivebycompromise":                "drivebycompromise",
	"exploitpublicfacingapplication":   "exploitpublicfacingapplication",
	"externalremoteservices":           "externalremoteservices",
	"hardwareadditions":                "hardwareadditions",
	"phishing":                         "phishing",
	"replicationthroughremovablemedia": "replicationthroughremovablemedia",
	"supplychaincompromise":            "supplychaincompromise",
	"trustedrelationship":              "trustedrelationship",
	"validaccounts":                    "validaccounts",

	// known aliases and misspellings
	"phising": "phishing",

	"replication through removable media": "replicationthroughremovablemedia",
	"replication-through-removable-media": "replicationthroughremovablemedia",

	"compromise (driveby)": "drivebycompromise",
	"drive by compromise":  "drivebycompromise",
	"drive-by-compromise":  "drivebycompromise",

	"content injection": "contentinjection",
	"content_injection": "contentinjection",

	"explaoit-public facing": "exploitpublicfacingapplication",
	"exploit public facing":  "exploitpublicfacingapplication",

	"external remote service": "externalremoteservices",
	"external-remote-service": "externalremoteservices",

	"supply chain compromise": "supplychaincompromise",
	"supply_chain_compromise": "supplychaincompromise",

	"trusted relationship": "trustedrelationship",
	"trusted-relationship": "trustedrelationship",

	"valid accounts":  "validaccounts",
	"valid-accounts":  "validaccounts",
	"valida_accounts": "validaccounts",
}

// NormalizeCategory uses direct mapping for known misspellings to normalize
// categories.
func NormalizeCategory(category string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(category))
	value, ok := categoryMapping[key]
	if !ok {
		return "", fmt.Errorf("can't find a category mapping for key %q", key)
	}
	return value, nil
}
