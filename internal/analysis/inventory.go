package analysis

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Inventory counts each instance once, without retaining identifiers or provider messages.
type Inventory struct {
	Provider     string `json:"provider"`
	Total        int    `json:"total"`
	Running      int    `json:"running"`
	Stopped      int    `json:"stopped"`
	Transitional int    `json:"transitional"`
	Failed       int    `json:"failed"`
	Unknown      int    `json:"unknown"`
}

var errInventoryInvalid = errors.New("invalid or incomplete cloud inventory")

// ParseInventory accepts a complete native CLI response. Never return counts
// from a partial page, an oversized list or a list containing a malformed row.
func ParseInventory(provider, raw string) (Inventory, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	s := Inventory{Provider: provider}
	var err error
	switch provider {
	case "aws":
		err = s.readEC2Page(d)
	case "gcp", "azure", "yandex", "selectel", "vk":
		err = s.readRows(d)
	default:
		return Inventory{}, errors.New("unsupported cloud inventory provider")
	}
	if err != nil {
		return Inventory{}, err
	}
	if d.Decode(new(any)) != io.EOF {
		return Inventory{}, errInventoryInvalid
	}
	return s, nil
}

// Stream the EC2 array under the same row limit, whether NextToken comes
// before or after it. Multiple result arrays would make the page ambiguous.
func (s *Inventory) readEC2Page(d *json.Decoder) error {
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return errInventoryInvalid
	}
	var seenRows, seenToken bool
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return errInventoryInvalid
		}
		switch key {
		case "InstanceStatuses":
			if seenRows {
				return errInventoryInvalid
			}
			seenRows = true
			if err := s.readRows(d); err != nil {
				return err
			}
		case "NextToken":
			var token string
			if seenToken || d.Decode(&token) != nil || token != "" {
				return errInventoryInvalid
			}
			seenToken = true
		default:
			return errInventoryInvalid
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') || !seenRows {
		return errInventoryInvalid
	}
	return nil
}

func (s *Inventory) readRows(d *json.Decoder) error {
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return errInventoryInvalid
	}
	for d.More() {
		if s.Total >= 100 {
			return errors.New("cloud inventory exceeds 100 instances")
		}
		var row inventoryRow
		if d.Decode(&row) != nil {
			return errInventoryInvalid
		}
		switch row.classify(s.Provider) {
		case inventoryRunning:
			s.Running++
		case inventoryStopped:
			s.Stopped++
		case inventoryTransitional:
			s.Transitional++
		case inventoryFailed:
			s.Failed++
		case inventoryUnknown:
			s.Unknown++
		default:
			return errInventoryInvalid
		}
		s.Total++
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
		return errInventoryInvalid
	}
	return nil
}

type inventoryState int

const (
	inventoryInvalid inventoryState = iota
	inventoryRunning
	inventoryStopped
	inventoryTransitional
	inventoryFailed
	inventoryUnknown
)

type ec2Check struct{ Status string }

type inventoryRow struct {
	Status                        string `json:"status"`
	ServerStatus                  string `json:"Status"`
	PowerState, ProvisioningState string
	InstanceState                 struct{ Name string }
	InstanceStatus, SystemStatus  ec2Check
	AttachedEbsStatus             *ec2Check
}

func (r inventoryRow) classify(provider string) inventoryState {
	switch provider {
	case "aws":
		return r.ec2State()
	case "azure":
		return r.azureState()
	case "gcp":
		switch strings.TrimSpace(r.Status) {
		case "":
			return inventoryInvalid
		case "RUNNING":
			return inventoryRunning
		case "TERMINATED", "SUSPENDED":
			return inventoryStopped
		case "PENDING", "PROVISIONING", "STAGING", "STOPPING", "SUSPENDING", "REPAIRING", "PENDING_STOP", "PENDING_SUSPEND":
			return inventoryTransitional
		case "ERROR", "FAILED":
			return inventoryFailed
		}
	case "yandex":
		switch strings.TrimSpace(r.Status) {
		case "":
			return inventoryInvalid
		case "RUNNING":
			return inventoryRunning
		case "STOPPED":
			return inventoryStopped
		case "PROVISIONING", "STARTING", "STOPPING", "RESTARTING", "UPDATING", "DELETING":
			return inventoryTransitional
		case "ERROR", "CRASHED":
			return inventoryFailed
		}
	case "selectel", "vk":
		switch strings.TrimSpace(r.ServerStatus) {
		case "":
			return inventoryInvalid
		case "ACTIVE":
			return inventoryRunning
		case "SHUTOFF", "PAUSED", "SUSPENDED", "SHELVED", "SHELVED_OFFLOADED", "DELETED", "SOFT_DELETED":
			return inventoryStopped
		case "BUILD", "REBOOT", "HARD_REBOOT", "REBUILD", "MIGRATING", "PASSWORD", "RESCUE",
			"RESIZE", "VERIFY_RESIZE", "REVERT_RESIZE":
			return inventoryTransitional
		case "ERROR":
			return inventoryFailed
		}
	}
	return inventoryUnknown
}

func (r inventoryRow) ec2State() inventoryState {
	state := strings.TrimSpace(r.InstanceState.Name)
	if state == "" {
		return inventoryInvalid
	}
	instance, system, ebs := r.InstanceStatus.Status, r.SystemStatus.Status, r.AttachedEbsStatus
	if instance == "impaired" || system == "impaired" || (ebs != nil && ebs.Status == "impaired") {
		return inventoryFailed
	}
	switch state {
	case "running":
		// EC2 can report running before either reachability check finishes.
		if instance == "ok" && system == "ok" && (ebs == nil || ebs.Status == "ok") {
			return inventoryRunning
		}
	case "stopped", "terminated":
		return inventoryStopped
	case "pending", "stopping", "shutting-down":
		return inventoryTransitional
	}
	return inventoryUnknown
}

func (r inventoryRow) azureState() inventoryState {
	provisioning := strings.TrimSpace(r.ProvisioningState)
	// A failed deployment may never acquire a power state.
	switch provisioning {
	case "Failed", "Canceled", "Cancelled":
		return inventoryFailed
	}
	power := strings.TrimSpace(r.PowerState)
	if power == "" || provisioning == "" {
		return inventoryInvalid
	}
	switch provisioning {
	case "Creating", "Updating", "Deleting", "Migrating":
		return inventoryTransitional
	case "Succeeded":
		switch power {
		case "VM running":
			return inventoryRunning
		case "VM stopped", "VM deallocated", "VM hibernated":
			return inventoryStopped
		case "VM starting", "VM stopping", "VM deallocating", "VM hibernating":
			return inventoryTransitional
		}
	}
	return inventoryUnknown
}
