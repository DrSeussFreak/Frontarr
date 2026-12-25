package main

import (
	"log"
	"os"
	"time"
	_ "time/tzdata" // every zone, even in a minimal container
)

// The time zone is set in Frontarr (Customize), not in the compose file. It
// decides dates in smart-list rules and the times in the log. Without one,
// TZ is used if it's set, and otherwise UTC.

var startZone = time.Local

func applyZone(name string) error {
	if name == "" {
		time.Local = startZone
		return nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return err
	}
	time.Local = loc
	return nil
}

func (a *app) loadZone() {
	if err := applyZone(a.st.kv("time_zone")); err != nil {
		log.Printf("time zone: %v", err)
	}
}

func (a *app) zoneInfo(c *call) (any, error) {
	return map[string]any{"zone": a.st.kv("time_zone"), "using": time.Local.String(), "fromEnv": os.Getenv("TZ")}, nil
}

func (a *app) saveZone(c *call) (any, error) {
	var in struct{ Zone string }
	if err := c.body(&in); err != nil {
		return nil, err
	}
	if !c.u.Owner {
		return nil, httpErr{403, "Only the owner of the Plex server can change the time zone."}
	}
	if in.Zone != "" {
		if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "Local" {
			return nil, bad("Frontarr doesn't know that time zone.")
		}
	}
	if err := a.st.setKV("time_zone", in.Zone); err != nil {
		return nil, err
	}
	applyZone(in.Zone)
	return a.zoneInfo(c)
}
