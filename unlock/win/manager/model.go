package manager

type viewState struct {
	serviceOwned                                   bool   // The verified SCM entry exists.
	stage                                          string // Display only, never used to authorize a task.
	Patch                                          bool
	Upgrade, Unknown                               bool // known previous release, or mismatched components
	Legacy                                         string
	PhoneIP, PhoneCode, LastApproval               string
	Account                                        string   // PC 名 + 用户名
	Networks                                       []string // available NIC choices, 0 by default
	Selected                                       int      // chosen when installed
	Installed, Paired, Rehearsed, Enabled, Running bool
	CanInstall                                     bool     // supported local user, suitable network
	Notice                                         string   // error details or tips
	Pin                                            string   // 12 characters
	QR                                             [][]bool // true black, includes quiet zone; nil if paired/expired/unavailable
	Seconds                                        int      // QR left to expire
}
