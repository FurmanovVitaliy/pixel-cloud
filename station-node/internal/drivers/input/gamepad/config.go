package gamepad

// ControllerConfig defines input mapping configuration.
type ControllerConfig struct {
	Name         string         `json:"name"`
	Vendor       string         `json:"vendor"`
	Product      string         `json:"product"`
	Buttons      map[string]int `json:"buttons"`       // JSON key -> uinput button code
	LeftStick    string         `json:"left_stick"`    // JSON key for left stick
	RightStick   string         `json:"right_stick"`   // JSON key for right stick
	LeftTrigger  string         `json:"left_trigger"`  // JSON key for left trigger
	RightTrigger string         `json:"right_trigger"` // JSON key for right trigger
}

// ExternalControllerConfig represents external JSON configuration format.
type ExternalControllerConfig struct {
	Name    string            `json:"name"`
	Vendor  string            `json:"vendor"`
	Product string            `json:"product"`
	Buttons map[string]string `json:"buttons"` // "btn0": "ButtonSouth"
	Sticks  struct {
		Left  string `json:"left"`  // "axes0"
		Right string `json:"right"` // "axes1"
	} `json:"sticks"`
	Triggers struct {
		Left  string `json:"left"`  // "trigger1"
		Right string `json:"right"` // "trigger2"
	} `json:"triggers"`
}
