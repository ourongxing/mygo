//go:build !darwin

package spritestack

func newDevice(a *Assets) (device, error) { return softwareDevice(a) }
