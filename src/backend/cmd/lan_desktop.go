package main

import "errors"

const lanSetupProtocol = "ohara-lan://setup"

func handleDesktopLANCommand(args []string) (bool, error) {
	if len(args) == 0 {
		delegated, err := installLANCompanion()
		if err != nil || delegated {
			return true, err
		}
		return true, runLANSetup(true, true)
	}
	if len(args) == 1 {
		switch args[0] {
		case "--register":
			return true, registerCurrentLANCompanion()
		case lanSetupProtocol, lanSetupProtocol + "/":
			return true, runLANSetup(true, true)
		}
	}
	if args[0] == "lan" {
		return false, nil
	}
	return true, errors.New("unknown Ohara LAN companion command")
}
