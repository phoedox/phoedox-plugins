package main

// Options are the plugin's settings (schemas/settings.json).
type Options struct {
	// LivingPublic: how pictures for readers outside the project show
	// living people: anonymous, omit or show.
	LivingPublic string `json:"living_public"`
	// LivingExport: the same for GEDCOM exports.
	LivingExport string `json:"living_export"`
	// LivingYears: without a death, people born longer ago count as deceased.
	LivingYears int `json:"living_years"`
}

func (o Options) withDefaults() Options {
	if o.LivingPublic == "" {
		o.LivingPublic = "anonymous"
	}
	if o.LivingExport == "" {
		o.LivingExport = "anonymous"
	}
	if o.LivingYears < 80 || o.LivingYears > 150 {
		o.LivingYears = 110
	}
	return o
}

// Deceased tells whether anything says the person has died.
func (p *Person) Deceased() bool {
	if p.Death.Known() || p.Death.Text != "" || p.Burial.Known() || p.Burial.Text != "" {
		return true
	}
	for _, k := range []string{"cause_of_death", "grave"} {
		if attr(p.Entity, k) != "" {
			return true
		}
	}
	return p.PlaceOf(relDied) != nil || p.PlaceOf(relBuried) != nil
}

// Living tells whether the person is probably alive in the year now. It
// errs on the side of living: without dates, people count as living unless
// relatives' dates show they were born long ago.
func (f *Family) Living(p *Person, now, years int) bool {
	switch attr(p.Entity, "living") {
	case "yes":
		return true
	case "no":
		return false
	}
	if p.Deceased() {
		return false
	}
	limit := now - years
	if y := bornYear(p); y > 0 {
		return y > limit
	}
	// Born at most 13 years before the first child ...
	for _, c := range p.Children {
		if y := bornYear(c); y > 0 && y-13 <= limit {
			return false
		}
	}
	// ... at most 60 years after a parent, 30 years apart from a partner.
	for _, par := range p.Parents {
		if y := bornYear(par); y > 0 && y+60 <= limit {
			return false
		}
	}
	for _, pa := range p.Partners {
		if y := bornYear(pa.With); y > 0 && y+30 <= limit {
			return false
		}
	}
	return true
}

func bornYear(p *Person) int {
	if p.Birth.Known() {
		if p.Birth.Qual == "between" && p.Birth.To != nil {
			return p.Birth.To.Year
		}
		return p.Birth.Year
	}
	if p.Baptism.Known() {
		return p.Baptism.Year
	}
	return 0
}

// Privacy decides what readers outside the project see of a person.
type Privacy struct {
	f     *Family
	now   int
	years int
	// Mode is anonymous, omit or show.
	Mode string
}

// Hidden: leave the person out. Anonymous: show "living person" only.
func (pv Privacy) Hidden(p *Person) bool {
	return pv.Mode == "omit" && pv.f.Living(p, pv.now, pv.years)
}

func (pv Privacy) Anonymous(p *Person) bool {
	return pv.Mode == "anonymous" && pv.f.Living(p, pv.now, pv.years)
}

// open is the privacy inside the project: everyone is shown.
func open() Privacy { return Privacy{Mode: "show"} }
