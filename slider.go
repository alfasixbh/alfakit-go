package alfakit

import (
	"context"
	"math"
	"slices"
	"sort"
	"strconv"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// maxPips is the most pips a slider shows (PHP Slider::MAX_PIPS).
const maxPips = 101

// PipsMode is how a slider places its pips (PHP PipsMode).
type PipsMode int

// The pips modes.
const (
	// PipsSteps puts a pip on every step.
	PipsSteps PipsMode = iota + 1
	// PipsPositions puts pips at percentages of the track (PipsValues).
	PipsPositions
	// PipsCount spreads a number of pips evenly (PipsCount).
	PipsCount
	// PipsValues puts pips on values (PipsValues).
	PipsValues
)

// sliderFlags is a flag for every handle, or one per handle (or per track part).
type sliderFlags struct {
	all  bool
	each []bool
}

func flagsOf(each []bool) sliderFlags {
	if len(each) == 0 {
		return sliderFlags{all: true}
	}
	return sliderFlags{each: each}
}

func (f sliderFlags) schema() any {
	if len(f.each) > 0 {
		return f.each
	}
	if f.all {
		return true
	}
	return nil
}

type nonLinearPoint struct {
	percent, value, step float64
}

type pip struct {
	value float64
	kind  int
}

// Slider picks a number, or a range of numbers, on a track, with pips computed on the
// server as PHP computes them. PHP: Forms\Components\Slider.
type Slider struct {
	fieldBase[*Slider]

	min, max      float64
	step          float64
	decimalPlaces *int
	multiple      *bool
	tooltips      sliderFlags
	pips          bool
	pipsMode      PipsMode
	pipsDensity   float64
	pipsValues    []float64
	pipsCount     int
	steppedPips   bool
	pipsFilter    func(value float64, kind int) int
	rangePadding  *[2]float64
	rtl           *bool
	behavior      []string
	nonLinear     []nonLinearPoint
	fillTrack     sliderFlags
	vertical      bool
	topToBottom   bool
	minDifference *float64
	maxDifference *float64
}

// NewSlider returns a slider from 0 to 100 for a state path.
func NewSlider(name string) *Slider {
	f := &Slider{min: 0, max: 100}
	f.fieldBase = newFieldBase(f, name)
	return f
}

// ComponentType is "Slider".
func (f *Slider) ComponentType() string { return "Slider" }

// MinValue is the track's start (default 0).
func (f *Slider) MinValue(value float64) *Slider { f.min = value; return f }

// MaxValue is the track's end (default 100).
func (f *Slider) MaxValue(value float64) *Slider { f.max = value; return f }

// Range is the track's start and end.
func (f *Slider) Range(min, max float64) *Slider { f.min, f.max = min, max; return f }

// Step is the step between values (default 1, or one unit of DecimalPlaces).
func (f *Slider) Step(step float64) *Slider { f.step = step; return f }

// DecimalPlaces rounds values to this many decimals.
func (f *Slider) DecimalPlaces(places int) *Slider { f.decimalPlaces = &places; return f }

// Multiple picks a range: the state is a list of values, one per handle.
func (f *Slider) Multiple() *Slider { multiple := true; f.multiple = &multiple; return f }

// Tooltips shows the value over the handles: all of them, or per handle.
func (f *Slider) Tooltips(each ...bool) *Slider { f.tooltips = flagsOf(each); return f }

// Pips shows marks along the track, placed by mode (0: one per step, labelled every tenth).
func (f *Slider) Pips(mode PipsMode) *Slider { f.pips, f.pipsMode = true, mode; return f }

// PipsDensity adds an unlabelled pip every this many percent of the track.
func (f *Slider) PipsDensity(percent float64) *Slider { f.pipsDensity = percent; return f }

// PipsValues are the values (PipsValues) or percentages (PipsPositions) of the pips.
func (f *Slider) PipsValues(values ...float64) *Slider { f.pipsValues = values; return f }

// PipsCount is how many pips PipsCount spreads.
func (f *Slider) PipsCount(count int) *Slider { f.pipsCount = count; return f }

// SteppedPips moves labelled pips onto steps.
func (f *Slider) SteppedPips() *Slider { f.steppedPips = true; return f }

// PipsFilter changes each pip's kind: -1 hides it, 0 is a small mark, 1 a labelled one, 2 a
// large one.
func (f *Slider) PipsFilter(filter func(value float64, kind int) int) *Slider {
	f.pipsFilter = filter
	return f
}

// RangePadding keeps the handles this far from the track's start and end.
func (f *Slider) RangePadding(start, end float64) *Slider {
	f.rangePadding = &[2]float64{math.Max(start, 0), math.Max(end, 0)}
	return f
}

// RTL runs the track right to left (true) or left to right (false) whatever the page.
func (f *Slider) RTL(rtl bool) *Slider { f.rtl = &rtl; return f }

// Behavior is how the handles move: `tap`, `drag`, `fixed`, `snap`, `unconstrained`,
// `smooth-steps`.
func (f *Slider) Behavior(behavior ...string) *Slider {
	known := []string{"tap", "drag", "fixed", "snap", "unconstrained", "smooth-steps"}
	f.behavior = nil
	for _, item := range behavior {
		if slices.Contains(known, item) && !slices.Contains(f.behavior, item) {
			f.behavior = append(f.behavior, item)
		}
	}
	return f
}

// NonLinearPoint puts value at percent of the track, with its own step from there (0: the
// previous step).
func (f *Slider) NonLinearPoint(percent, value, step float64) *Slider {
	if percent > 0 && percent < 100 {
		f.nonLinear = append(f.nonLinear, nonLinearPoint{percent, value, math.Max(step, 0)})
		sort.SliceStable(f.nonLinear, func(i, j int) bool { return f.nonLinear[i].percent < f.nonLinear[j].percent })
	}
	return f
}

// FillTrack colors the track: all of it between handles, or per part.
func (f *Slider) FillTrack(each ...bool) *Slider { f.fillTrack = flagsOf(each); return f }

// Vertical stands the track up (from top to bottom when topToBottom).
func (f *Slider) Vertical(topToBottom bool) *Slider {
	f.vertical, f.topToBottom = true, topToBottom
	return f
}

// MinDifference is the least distance between a range's handles.
func (f *Slider) MinDifference(difference float64) *Slider { f.minDifference = &difference; return f }

// MaxDifference is the greatest distance between a range's handles.
func (f *Slider) MaxDifference(difference float64) *Slider { f.maxDifference = &difference; return f }

func (f *Slider) resolvedStep() float64 {
	switch {
	case f.step > 0:
		return f.step
	case f.decimalPlaces != nil && *f.decimalPlaces > 0:
		return math.Pow10(-*f.decimalPlaces)
	}
	return 1
}

func (f *Slider) isMultiple(s *Scope) bool {
	if f.multiple != nil {
		return *f.multiple
	}
	if _, ok := f.defaultValue.([]any); ok && f.hasDefault {
		return true
	}
	if s.Record != nil {
		if value := s.Record.Get(f.StatePath()); value != nil {
			_, ok := storedList(value)
			return ok
		}
	}
	_, ok := s.Get(f.StatePath()).([]any)
	return ok
}

func (f *Slider) padding() [2]float64 {
	if f.rangePadding == nil {
		return [2]float64{}
	}
	return *f.rangePadding
}

func (f *Slider) round(value float64) float64 {
	if f.decimalPlaces != nil {
		if *f.decimalPlaces <= 0 {
			return math.Round(value)
		}
		factor := math.Pow10(*f.decimalPlaces)
		return math.Round(value*factor) / factor
	}
	return math.Round(value*1e10) / 1e10
}

type sliderSection struct {
	fromPercent, toPercent, fromValue, toValue, step float64
}

func (f *Slider) sections() []sliderSection {
	type point struct {
		percent, value, step float64
	}
	points := []point{{0, f.min, f.resolvedStep()}}
	for _, p := range f.nonLinear {
		points = append(points, point(p))
	}
	points = append(points, point{100, f.max, 0})
	step := f.resolvedStep()
	var sections []sliderSection
	for i := 0; i+1 < len(points); i++ {
		if points[i].step > 0 {
			step = points[i].step
		}
		sections = append(sections, sliderSection{points[i].percent, points[i+1].percent, points[i].value, points[i+1].value, step})
	}
	return sections
}

func clamp(value, low, high float64) float64 { return math.Max(low, math.Min(high, value)) }

func (f *Slider) valueToPercent(value float64) float64 {
	for _, s := range f.sections() {
		if value <= s.toValue || s.toPercent >= 100 {
			if s.toValue == s.fromValue {
				return s.fromPercent
			}
			ratio := clamp((value-s.fromValue)/(s.toValue-s.fromValue), 0, 1)
			return s.fromPercent + ratio*(s.toPercent-s.fromPercent)
		}
	}
	return 100
}

func (f *Slider) percentToValue(percent float64, snap bool) float64 {
	for _, s := range f.sections() {
		if percent <= s.toPercent || s.toPercent >= 100 {
			ratio := 0.0
			if s.toPercent != s.fromPercent {
				ratio = clamp((percent-s.fromPercent)/(s.toPercent-s.fromPercent), 0, 1)
			}
			value := s.fromValue + ratio*(s.toValue-s.fromValue)
			if snap && s.step > 0 {
				value = math.Min(s.toValue, s.fromValue+math.Round((value-s.fromValue)/s.step)*s.step)
			}
			return f.round(value)
		}
	}
	return f.max
}

func (f *Slider) defaultPips(density float64) []pip {
	interval := density
	if interval <= 0 {
		interval = f.resolvedStep()
	}
	if interval <= 0 {
		interval = 1
	}
	for (f.max-f.min)/interval > maxPips-1 {
		interval *= 2
	}
	var values []float64
	for index := 0.0; f.min+index*interval < f.max+interval/1e6; index++ {
		values = append(values, f.round(math.Min(f.min+index*interval, f.max)))
	}
	if len(values) == 0 || values[len(values)-1] != f.max {
		values = append(values, f.max)
	}
	labelEvery := max(int(math.Ceil(float64(len(values)-1)/10)), 1)
	last := len(values) - 1
	pips := make([]pip, len(values))
	for i, value := range values {
		kind := 0
		if i%labelEvery == 0 || i == last {
			kind = 1
		}
		pips[i] = pip{value, kind}
	}
	return pips
}

func (f *Slider) modePips(density float64) []pip {
	var pips []pip
	switch f.pipsMode {
	case PipsSteps:
		points := []float64{f.min, f.max}
		for _, p := range f.nonLinear {
			points = append(points, p.value)
		}
		for _, s := range f.sections() {
			count := 0
			if s.step > 0 {
				count = int(math.Floor((s.toValue-s.fromValue)/s.step + 1e-9))
			}
			every := max(int(math.Ceil(float64(count)/(maxPips-1))), 1)
			for index := 0; index <= count; index += every {
				value := s.fromValue + float64(index)*s.step
				kind := 2
				if slices.Contains(points, value) {
					kind = 1
				}
				pips = append(pips, pip{value, kind})
			}
			pips = append(pips, pip{s.toValue, 1})
		}
	case PipsPositions:
		for _, percent := range f.pipsValues {
			pips = append(pips, pip{f.percentToValue(clamp(percent, 0, 100), false), 1})
		}
	case PipsCount:
		count := f.pipsCount
		if count == 0 && len(f.pipsValues) > 0 {
			count = int(f.pipsValues[0])
		}
		if count == 0 {
			count = 2
		}
		count = min(max(count, 2), maxPips)
		for index := range count {
			pips = append(pips, pip{f.percentToValue(float64(index)*100/float64(count-1), false), 1})
		}
	case PipsValues:
		for _, value := range f.pipsValues {
			pips = append(pips, pip{value, 1})
		}
	}
	if density > 0 {
		density = math.Max(density, 100.0/(maxPips-1))
		for percent := 0.0; percent <= 100+1e-9; percent += density {
			pips = append(pips, pip{f.percentToValue(math.Min(percent, 100), false), 0})
		}
	}
	return pips
}

// pipList is the pips as the renderers draw them: value, percent of the track, kind.
func (f *Slider) pipList() []Map {
	if f.max <= f.min {
		return []Map{}
	}
	density := math.Max(f.pipsDensity, 0)
	var candidates []pip
	if f.pipsMode != 0 {
		candidates = f.modePips(density)
	} else {
		candidates = f.defaultPips(density)
	}
	if f.steppedPips {
		for i := range candidates {
			if candidates[i].kind != 0 {
				candidates[i].value = f.percentToValue(f.valueToPercent(candidates[i].value), true)
			}
		}
	}
	type placed struct {
		value, percent float64
		kind           int
	}
	var pips []placed
	for _, candidate := range candidates {
		value := f.round(candidate.value)
		kind := candidate.kind
		if f.pipsFilter != nil {
			kind = f.pipsFilter(value, kind)
		}
		if kind < 0 || value < f.min || value > f.max {
			continue
		}
		percent := math.Round(f.valueToPercent(value)*1e4) / 1e4
		found := false
		for i := range pips {
			if pips[i].value == value {
				found = true
				if pips[i].kind != 1 && kind != 0 {
					pips[i] = placed{value, percent, min(kind, 2)}
				}
				break
			}
		}
		if !found {
			pips = append(pips, placed{value, percent, min(kind, 2)})
		}
	}
	sort.SliceStable(pips, func(i, j int) bool { return pips[i].percent < pips[j].percent })
	list := make([]Map, len(pips))
	for i, p := range pips {
		list[i] = Map{"value": jsonNumber(p.value), "percent": jsonNumber(p.percent), "type": p.kind}
	}
	return list
}

// ToSchema is the slider in the schema contract.
func (f *Slider) ToSchema(c *SchemaContext) Map {
	m := f.baseSchema("Slider", c.Scope)
	m["min"] = jsonNumber(f.min)
	m["max"] = jsonNumber(f.max)
	m["step"] = jsonNumber(f.resolvedStep())
	putInt(m, "decimalPlaces", f.decimalPlaces)
	putBool(m, "multiple", f.isMultiple(c.Scope))
	putValue(m, "tooltips", f.tooltips.schema())
	if f.pips {
		m["pips"] = true
		if f.pipsDensity > 0 {
			m["pipsDensity"] = jsonNumber(f.pipsDensity)
		}
		m["pipList"] = f.pipList()
	}
	if padding := f.padding(); padding != [2]float64{} {
		m["rangePadding"] = []any{jsonNumber(padding[0]), jsonNumber(padding[1])}
	}
	if f.rtl != nil {
		m["rtl"] = *f.rtl
	}
	if len(f.behavior) > 0 && !(len(f.behavior) == 1 && f.behavior[0] == "tap") {
		m["behavior"] = f.behavior
	}
	if len(f.nonLinear) > 0 {
		points := make([]Map, len(f.nonLinear))
		for i, p := range f.nonLinear {
			points[i] = Map{"percent": jsonNumber(p.percent), "value": jsonNumber(p.value)}
			if p.step > 0 {
				points[i]["step"] = jsonNumber(p.step)
			}
		}
		m["nonLinearPoints"] = points
	}
	putValue(m, "fillTrack", f.fillTrack.schema())
	putBool(m, "vertical", f.vertical)
	putBool(m, "topToBottom", f.vertical && (f.topToBottom || (f.rtl != nil && !*f.rtl)))
	putValue(m, "minDifference", number(f.minDifference))
	putValue(m, "maxDifference", number(f.maxDifference))
	return m
}

func (f *Slider) cast(value any) float64 {
	n, _ := toFloat(value)
	if f.decimalPlaces != nil {
		return f.round(n)
	}
	return n
}

// storedList reads a list or its JSON.
func storedList(value any) ([]any, bool) {
	switch v := value.(type) {
	case []any:
		return v, true
	case string, []byte:
		items := toList(v)
		text, _ := textOf(v)
		if len(text) > 0 && text[0] == '[' {
			return items, true
		}
	}
	return nil, false
}

// DefaultState is the default, [min, max] for a range, or null.
func (f *Slider) DefaultState(s *Scope) any {
	switch {
	case f.hasDefault:
		return f.defaultValue
	case f.isMultiple(s):
		return []any{jsonNumber(f.min), jsonNumber(f.max)}
	}
	return nil
}

// Hydrate reads the stored number (or list, or its JSON).
func (f *Slider) Hydrate(r *Record, _ *Scope) any {
	value := r.Get(f.StatePath())
	if items, ok := storedList(value); ok {
		return items
	}
	return value
}

// Dehydrate saves numbers (a sorted list for a range).
func (f *Slider) Dehydrate(value any, s *Scope) (any, bool) {
	if f.isMultiple(s) {
		items, _ := storedList(value)
		values := make([]float64, len(items))
		for i, item := range items {
			values[i] = f.cast(item)
		}
		sort.Float64s(values)
		out := make([]any, len(values))
		for i, v := range values {
			out[i] = jsonNumber(v)
		}
		return out, f.keep(s)
	}
	if value == nil || value == "" {
		return nil, f.keep(s)
	}
	return jsonNumber(f.cast(value)), f.keep(s)
}

// normalize reads typed numbers, so the bounds compare values.
func (f *Slider) normalize(value any) any {
	if items, ok := value.([]any); ok {
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = numberInput(item, false)
		}
		return out
	}
	return numberInput(value, false)
}

func (f *Slider) valueRules() []Rule {
	padding := f.padding()
	low, high := f.min+padding[0], f.max-padding[1]
	return []Rule{
		NewRule("numeric", rule.Numeric),
		NewRule("min:"+phpFloat(low), rule.Min(low)),
		NewRule("max:"+phpFloat(high), rule.Max(high)),
	}
}

// Rules are `numeric` and the bounds; a range is a list of at least one value with the
// differences checked, and each handle's value required within the bounds.
func (f *Slider) Rules(s *Scope) FieldRules {
	if !f.isMultiple(s) {
		return f.baseRules(s, f.valueRules()...)
	}
	rules := f.baseRules(s, NewRule("array", isList), NewRule("min:1", rule.Min(1)), Rule{Check: f.differences(s)})
	items, _ := s.Get(f.StatePath()).([]any)
	for i := range items {
		item := FieldRules{Label: f.LabelText(), Required: true}
		item.Add(f.valueRules()...)
		rules.Nest(strconv.Itoa(i), item)
	}
	return rules
}

// differences checks the distance between a range's handles.
func (f *Slider) differences(s *Scope) validation.Rule {
	return rule.Func(func(_ context.Context, field validation.Field) error {
		items, ok := field.Value.([]any)
		if !ok {
			return nil
		}
		values := make([]float64, 0, len(items))
		for _, item := range items {
			n, ok := toFloat(item)
			if !ok {
				return nil
			}
			values = append(values, n)
		}
		sort.Float64s(values)
		for i := 1; i < len(values); i++ {
			difference := values[i] - values[i-1]
			if (f.minDifference != nil && difference < *f.minDifference) || (f.maxDifference != nil && difference > *f.maxDifference) {
				low, high := 0.0, f.max-f.min
				if f.minDifference != nil {
					low = *f.minDifference
				}
				if f.maxDifference != nil {
					high = *f.maxDifference
				}
				message := translatorOf(s).T("forms.slider.difference", "min", phpFloat(low), "max", phpFloat(high))
				return &validation.Failure{Rule: "between", Message: message}
			}
		}
		return nil
	})
}
