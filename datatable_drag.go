package main

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/gexiaosen/gedit/internal/datatable"
	"github.com/gexiaosen/gedit/internal/i18n"
)

// dtCardDrag is the payload a kanban card drags onto a lane column. The row
// index identifies the record to move; the lane key is read from the drop
// target, so a card can be dropped on another lane or on the ungrouped lane.
type dtCardDrag struct {
	rowIdx int
}

// dtBarDrag is the payload a gantt bar drags. Edge selects whether the whole
// bar shifts, the left edge moves, or the right edge moves; the anchor day is
// supplied by the bar the drag lands on.
type dtBarDrag struct {
	rowIdx int
	edge   string
}

const (
	dtEdgeMove  = "move"
	dtEdgeLeft  = "left"
	dtEdgeRight = "right"
)

var errRangeInvalid = errors.New("end date is earlier than start date")

// dtMoveCardToLane writes the board group field for rowIdx: a select field
// takes the lane value, a multi-select appends it, a checkbox takes the lane
// boolean, and dropping on the ungrouped lane clears the field. The write
// goes through the existing SetCell + tableDirty path, which snapshots the
// table on the next save.
func (a *app) dtMoveCardToLane(rowIdx int, laneKey string) {
	if a.dt == nil {
		return
	}
	boardCI := a.boardFieldIndex()
	if boardCI < 0 || rowIdx < 0 || rowIdx >= len(a.dt.Rows) {
		return
	}
	f := a.dt.Fields[boardCI]
	var newVal string
	if laneKey != "" {
		switch f.Type {
		case datatable.TypeMultiSelect:
			newVal = datatable.AppendMultiSelect(a.dt.Cell(rowIdx, boardCI), laneKey)
		case datatable.TypeCheckbox:
			newVal = canonicalBool(datatable.BoolValue(laneKey))
		default:
			newVal = laneKey
		}
	}
	canon, _ := datatable.NormalizeCell(f.Type, f.Options, newVal)
	if err := a.dt.SetCell(rowIdx, boardCI, canon); err != nil {
		a.dtEditErr = err.Error()
		return
	}
	a.tableDirty()
}

// dtRescheduleBar moves a gantt record's dates by edge against anchorDay. A
// move keeps the span and sets the start to the anchor day; the left edge
// sets the start, the right edge sets the end. An interval that ends before
// it starts is rejected without writing, so the bar reverts to its prior
// dates and the status line reports why.
func (a *app) dtRescheduleBar(rowIdx int, edge, anchorDay string) {
	if a.dt == nil || rowIdx < 0 || rowIdx >= len(a.dt.Rows) {
		return
	}
	startCI, endCI := a.dt.GanttColumns(a.dtWorking)
	if startCI < 0 {
		return
	}
	start := a.dt.Cell(rowIdx, startCI)
	end := start
	if endCI >= 0 && endCI != startCI {
		end = a.dt.Cell(rowIdx, endCI)
	}
	newStart, newEnd, err := rescheduleRange(start, end, edge, anchorDay)
	if err != nil {
		a.dtEditErr = i18n.T("dt.ganttInvalidRange")
		return
	}
	writeDate := func(ci int, v string) {
		if ci < 0 || ci >= len(a.dt.Fields) {
			return
		}
		canon, _ := datatable.NormalizeCell(a.dt.Fields[ci].Type, a.dt.Fields[ci].Options, v)
		_ = a.dt.SetCell(rowIdx, ci, canon)
	}
	writeDate(startCI, newStart)
	if endCI >= 0 && endCI != startCI {
		writeDate(endCI, newEnd)
	}
	a.tableDirty()
}

// rescheduleRange is the pure date math behind the gantt drag: day granularity
// (canonical YYYY-MM-DD), span-preserving move, and the illegal-interval
// rejection that makes the bar revert.
func rescheduleRange(start, end, edge, anchor string) (string, string, error) {
	s, okS := parseDay(start)
	if !okS {
		return "", "", errors.New("invalid start date")
	}
	e, okE := parseDay(end)
	if !okE {
		e = s
	}
	a, okA := parseDay(anchor)
	if !okA {
		return "", "", errors.New("invalid anchor date")
	}
	switch edge {
	case dtEdgeMove:
		span := e.Sub(s)
		days := int(math.Round(span.Hours() / 24))
		return fmtDay(a), fmtDay(a.AddDate(0, 0, days)), nil
	case dtEdgeLeft:
		if a.After(e) {
			return "", "", errRangeInvalid
		}
		return fmtDay(a), fmtDay(e), nil
	case dtEdgeRight:
		if a.Before(s) {
			return "", "", errRangeInvalid
		}
		return fmtDay(s), fmtDay(a), nil
	}
	return "", "", errors.New("unknown gantt drag edge")
}

const dayLayout = "2006-01-02"

func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(dayLayout, strings.TrimSpace(s))
	return t, err == nil
}

func fmtDay(t time.Time) string {
	return t.Format(dayLayout)
}
