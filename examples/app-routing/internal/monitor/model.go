// Package monitor is the /live page: a traffic chart island bound to two
// cells and a virtual log island bound to a collection. The server feeds
// both; buttons set the chart's window and the log's rate for every page.
package monitor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nkapatos/templatic/live"
)

// MaxPoints is the longest traffic series the server keeps.
const MaxPoints = 60

// Windows are the window sizes the chart buttons offer, in points.
var Windows = []int{15, 30, 60}

// ChartProps are the props of the traffic-chart island.
type ChartProps struct {
	// Series is requests per second, oldest first, at most MaxPoints long.
	Series []int `json:"series"`
	// Window is how many of the latest points the chart shows.
	Window int `json:"window"`
}

// WindowIn is the input of SetWindow.
type WindowIn struct {
	Points int `json:"points"`
}

// Validate refuses a window outside 2..MaxPoints.
func (in WindowIn) Validate() error {
	if in.Points < 2 || in.Points > MaxPoints {
		return live.Invalid("points", "pick 2 to "+strconv.Itoa(MaxPoints)+" points")
	}
	return nil
}

// SetWindow sets how many points every chart shows.
var SetWindow = live.NewCommand[WindowIn]("traffic.window")

// LogSize is how many rows the log keeps; the oldest drop off as rows arrive.
const LogSize = 10_000

// fallbackRows is how many of the newest rows the page shows without JavaScript.
const fallbackRows = 20

// Rates are the add rates the log buttons offer, in rows per second.
var Rates = []int{0, 1, 5, 20}

// Row is one log line.
type Row struct {
	ID    int    `json:"id"`
	At    string `json:"at"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Key is the row's item key in the log collection.
func (r Row) Key() string { return "r" + strconv.Itoa(r.ID) }

// LogTopic is the log collection's topic.
const LogTopic = "log.rows"

// LogProps are the props of the log-list island.
type LogProps struct {
	// Rows is the log, newest first, at most LogSize long; the island then
	// receives each change to it.
	Rows live.Snapshot[Row] `json:"rows"`
}

// RateIn is the input of SetRate.
type RateIn struct {
	PerSecond int `json:"perSecond"`
}

// Validate refuses a rate the page does not offer.
func (in RateIn) Validate() error {
	if !slices.Contains(Rates, in.PerSecond) {
		offered := make([]string, len(Rates))
		for i, r := range Rates {
			offered[i] = strconv.Itoa(r)
		}
		return live.Invalid("perSecond", "pick one of "+strings.Join(offered, ", ")+" rows a second")
	}
	return nil
}

// SetRate sets how many rows a second the server adds to the log.
var SetRate = live.NewCommand[RateIn]("log.rate")
