// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Package/version helpers for the install tier. The bifrost_package resource
// reads the installed version with `dpkg-query` (apt install) and compares it
// against the declared target to decide whether an install/upgrade is needed.
// Pure — unit-tested; the SSH transport merely runs the command strings built
// here.
package bifrost

import (
	"fmt"
	"strconv"
	"strings"
)

// DpkgQueryCmd renders the shell command that prints an installed package's
// version (empty output / non-zero exit when the package is absent). The
// `2>/dev/null || true` tail makes an absent package read as "" rather than an
// SSH error, so a first plan on a bare host does not hard-fail.
func DpkgQueryCmd(pkg string) string {
	return "dpkg-query -W -f='${Version}' " + shQuote(pkg) + " 2>/dev/null || true"
}

// ParseDpkgVersion normalizes `dpkg-query -W -f='${Version}'` output to a bare
// upstream version: it trims whitespace, drops a Debian epoch (`1:2.3` → `2.3`)
// and a Debian revision (`2.3-1` → `2.3`). Empty input (package absent) yields "".
func ParseDpkgVersion(out string) string {
	v := strings.TrimSpace(out)
	if v == "" {
		return ""
	}
	if i := strings.Index(v, ":"); i >= 0 {
		v = v[i+1:]
	}
	if i := strings.Index(v, "-"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// ParseVersion parses a dotted version into up to three numeric components.
// Missing trailing components default to 0 (e.g. "1.2" → 1.2.0). Extra
// components beyond patch are ignored. A leading "v" is tolerated.
func ParseVersion(s string) (major, minor, patch int, err error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return 0, 0, 0, fmt.Errorf("empty version string")
	}
	parts := strings.Split(s, ".")
	nums := make([]int, 3)
	for i := 0; i < 3 && i < len(parts); i++ {
		n, perr := strconv.Atoi(strings.TrimSpace(parts[i]))
		if perr != nil {
			return 0, 0, 0, fmt.Errorf("invalid version %q: component %q is not numeric", s, parts[i])
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], nil
}

// CompareVersions returns -1 if a < b, 0 if equal, +1 if a > b. A parse error on
// either side is returned; callers treat that as "cannot compare".
func CompareVersions(a, b string) (int, error) {
	amaj, amin, apat, err := ParseVersion(a)
	if err != nil {
		return 0, err
	}
	bmaj, bmin, bpat, err := ParseVersion(b)
	if err != nil {
		return 0, err
	}
	for _, pair := range [][2]int{{amaj, bmaj}, {amin, bmin}, {apat, bpat}} {
		switch {
		case pair[0] < pair[1]:
			return -1, nil
		case pair[0] > pair[1]:
			return 1, nil
		}
	}
	return 0, nil
}
