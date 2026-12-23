package library

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/benascode/fotosort/go/internal/media"
)

// Status of an event.
type Status string

// Open events still need a decision, skipped ones go to _Misc.
const (
	StatusOpen    Status = "open"
	StatusNamed   Status = "named"
	StatusSkipped Status = "skipped"
)

// Event is a group of assets that ends up in one folder.
type Event struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Status Status   `json:"status"`
	Assets []string `json:"assets"` // asset keys, oldest first
}

const (
	awayKm      = 50 // further from home than this counts as a trip
	busyDay     = 10 // photos per day that suggest an event without GPS
	minHomeDays = 5  // days with GPS per year needed to know where home is
)

type position struct{ lat, lon float64 }

func kmBetween(a, b position) float64 {
	rad := math.Pi / 180
	dLat, dLon := (b.lat-a.lat)*rad, (b.lon-a.lon)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(a.lat*rad)*math.Cos(b.lat*rad)*math.Pow(math.Sin(dLon/2), 2)
	return 2 * 6371 * math.Asin(math.Min(1, math.Sqrt(h)))
}

// proposeEvents groups dated, sorted assets. Every day is an event of its own,
// except that consecutive days are joined if all of them were spent away from
// home, or, where positions are missing, if many photos were taken on each.
func proposeEvents(assets []*Asset) [][]*Asset {
	var days [][]*Asset
	for _, a := range assets {
		if n := len(days); n > 0 && media.DayOf(days[n-1][0].Time).Equal(media.DayOf(a.Time)) {
			days[n-1] = append(days[n-1], a)
		} else {
			days = append(days, []*Asset{a})
		}
	}
	homes := findHomes(days)
	var out [][]*Asset
	for i, d := range days {
		if i > 0 && media.DayOf(d[0].Time).Sub(media.DayOf(days[i-1][0].Time)) == 24*time.Hour && sameTrip(days[i-1], d, homes) {
			out[len(out)-1] = append(out[len(out)-1], d...)
		} else {
			out = append(out, slices.Clone(d))
		}
	}
	return out
}

func sameTrip(a, b []*Asset, homes map[int]position) bool {
	awayA, knownA := isAway(a, homes)
	awayB, knownB := isAway(b, homes)
	if knownA && !awayA || knownB && !awayB {
		return false
	}
	return knownA && knownB || len(a) >= busyDay && len(b) >= busyDay
}

func dayPosition(day []*Asset) (position, bool) {
	var lat, lon []float64
	for _, a := range day {
		if a.HasGPS {
			lat, lon = append(lat, a.Lat), append(lon, a.Lon)
		}
	}
	if len(lat) == 0 {
		return position{}, false
	}
	slices.Sort(lat)
	slices.Sort(lon)
	return position{lat[len(lat)/2], lon[len(lon)/2]}, true
}

func isAway(day []*Asset, homes map[int]position) (away, known bool) {
	home, ok := homes[day[0].Time.Year()]
	pos, ok2 := dayPosition(day)
	if !ok || !ok2 {
		return false, false
	}
	return kmBetween(home, pos) > awayKm, true
}

// findHomes returns, per year, the area in which photos were taken on most days.
func findHomes(days [][]*Asset) map[int]position {
	type cell struct{ year, lat, lon int }
	count, first := map[cell]int{}, map[cell]position{}
	perYear := map[int]int{}
	for _, d := range days {
		pos, ok := dayPosition(d)
		if !ok {
			continue
		}
		c := cell{d[0].Time.Year(), int(math.Floor(pos.lat * 5)), int(math.Floor(pos.lon * 5))}
		if count[c] == 0 {
			first[c] = pos
		}
		count[c]++
		perYear[c.year]++
	}
	best := map[int]cell{}
	for c, n := range count {
		b, ok := best[c.year]
		if !ok || cmp.Or(cmp.Compare(n, count[b]), cmp.Compare(c.lat, b.lat), cmp.Compare(c.lon, b.lon)) > 0 {
			best[c.year] = c
		}
	}
	homes := map[int]position{}
	for y, c := range best {
		if perYear[y] >= minHomeDays {
			homes[y] = first[c]
		}
	}
	return homes
}
