package master

// UPS battery: a metric with the battery percentage that the UPS service of
// the same device reads. It has no check of its own and exists only next to
// that service; while the UPS reports no percentage its state is unknown.

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"coremon/internal/probe"
)

const (
	metricBattery  = "ups_battery"
	defaultBattery = 50.0 // percent
)

func (sv *Service) isBattery() bool { return sv.Method == metricBattery }

func (c *Checks) upsSvc() *Service {
	for _, sv := range c.Services {
		if sv.Method == probe.MethodNUT {
			return sv
		}
	}
	return nil
}

// charge is the percentage the UPS reported last, nil when it is not known now.
func (c *Checks) charge() *float64 {
	if u := c.upsSvc(); u != nil && !u.Paused && u.UPSNow != nil {
		return u.UPSNow.Charge
	}
	return nil
}

func (c *Checks) batteryPlace(sv *Service) (int, error) {
	if msg := c.metricTaken(sv); msg != "" {
		return http.StatusConflict, errors.New(msg)
	}
	u := c.upsSvc()
	switch {
	case u == nil || u.ID == sv.ID:
		return http.StatusBadRequest, errors.New("the battery is read with the UPS service: add that one first")
	case c.service(sv.ID) == nil && c.charge() == nil:
		return http.StatusConflict, errors.New("the UPS reports no battery percentage now")
	}
	return 0, nil
}

// noteBattery takes over the percentage of a check of the UPS service.
func (s *Server) noteBattery(c *Checks, ups *Service, at time.Time) {
	if ups.Method != probe.MethodNUT {
		return
	}
	pct := c.charge()
	if pct == nil {
		return
	}
	for _, sv := range c.Services {
		if !sv.isBattery() || sv.Paused {
			continue
		}
		fail := ""
		if *pct < sv.Limit {
			fail = fmt.Sprintf("the battery is at %s%%, less than %s%%", num(*pct), num(sv.Limit))
		}
		s.storeMetric(sv, *pct, true, num(*pct)+"% charged", fail, at)
	}
}

// upsChanged: another UPS starts the battery over, another kind of service removes it.
func (s *Server) upsChanged(r *http.Request, d *checkDev, sv *Service) {
	if sv.Method != probe.MethodNUT {
		s.dropBattery(r, d)
		return
	}
	for _, x := range d.Services {
		if x.isBattery() {
			s.resetService(x)
		}
	}
}

func (s *Server) dropBattery(r *http.Request, d *checkDev) {
	for _, x := range d.Services {
		if x.isBattery() {
			s.writeDevAudit(r, "device.service_removed", d.ID, d.Name, x.describe())
		}
	}
	d.Services = slices.DeleteFunc(slices.Clone(d.Services), (*Service).isBattery)
}
