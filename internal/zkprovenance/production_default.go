//go:build !production
// +build !production

package zkprovenance

func productionBuild() bool { return false }
