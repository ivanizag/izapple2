package izapple2

import (
	"fmt"
	"strings"

	"golang.org/x/exp/maps"
	"golang.org/x/exp/slices"
)

type executionTracer interface {
	connect(a *Apple2)
	inspect()
}

type traceBuilder struct {
	name            string
	description     string
	executionTracer executionTracer
	connectFunc     func(a *Apple2)
}

var traceFactory map[string]*traceBuilder

func getTracerFactory() map[string]*traceBuilder {
	if traceFactory != nil {
		return traceFactory
	}

	tracerFactory := make(map[string]*traceBuilder)

	tracerFactory["mos"] = &traceBuilder{
		name:            "mos",
		description:     "Trace MOS calls with Applecorn skipping terminal IO",
		executionTracer: newTraceApplecorn(true),
	}
	tracerFactory["mosfull"] = &traceBuilder{
		name:            "mosfull",
		description:     "Trace MOS calls with Applecorn",
		executionTracer: newTraceApplecorn(false),
	}
	tracerFactory["mli"] = &traceBuilder{
		name:            "mli",
		description:     "Trace ProDOS MLI calls",
		executionTracer: newTraceProDOS(),
	}
	tracerFactory["ucsd"] = &traceBuilder{
		name:            "ucsd",
		description:     "Trace UCSD system calls",
		executionTracer: newTracePascal(),
	}
	tracerFactory["cpu"] = &traceBuilder{
		name:        "cpu",
		description: "Trace CPU execution",
		connectFunc: func(a *Apple2) {
			a.cpuTrace = true
			a.cpu.SetTrace(true)
		},
	}
	tracerFactory["ss"] = &traceBuilder{
		name:        "ss",
		description: "Trace softswitches calls",
		connectFunc: func(a *Apple2) { a.io.setTrace(true) },
	}
	tracerFactory["ssreg"] = &traceBuilder{
		name:        "ssreg",
		description: "Trace softswitches registrations",
		connectFunc: func(a *Apple2) { a.io.setTraceRegistrations(true) },
	}
	tracerFactory["panicss"] = &traceBuilder{
		name:        "panicss",
		description: "Panic on unimplemented softswitches",
		connectFunc: func(a *Apple2) { a.io.setPanicNotImplemented(true) },
	}
	tracerFactory["cpm65"] = &traceBuilder{
		name:            "cpm65",
		description:     "Trace CPM65 BDOS calls skipping terminal IO",
		executionTracer: newTraceCpm65(true),
	}
	tracerFactory["cpm65full"] = &traceBuilder{
		name:            "cpm65full",
		description:     "Trace CPM65 BDOS calls",
		executionTracer: newTraceCpm65(false),
	}
	tracerFactory["cpm"] = &traceBuilder{
		name:            "cpm",
		description:     "Trace CPM BDOS calls skipping terminal IO",
		executionTracer: newTraceCpm(true),
	}
	tracerFactory["cpmfull"] = &traceBuilder{
		name:            "cpmfull",
		description:     "Trace CPM BDOS calls",
		executionTracer: newTraceCpm(false),
	}
	tracerFactory["rom"] = &traceBuilder{
		name:            "rom",
		description:     "Trace monitor ROM calls",
		executionTracer: newTraceMonitor(),
	}
	return tracerFactory
}

func availableTracers() []string {
	names := maps.Keys(getTracerFactory())
	slices.Sort(names)
	return names
}

func setupTracers(a *Apple2, paramString string) error {
	tracerFactory := getTracerFactory()
	tracerNames := splitConfigurationString(paramString, ',')
	for _, tracer := range tracerNames {
		tracer = strings.ToLower(strings.TrimSpace(tracer))
		if tracer == "none" {
			continue
		}
		builder, ok := tracerFactory[tracer]
		if !ok {
			return fmt.Errorf("unknown tracer %s", tracer)
		}
		if builder.connectFunc != nil {
			builder.connectFunc(a)
		}
		if builder.executionTracer != nil {
			a.addTracer(builder.executionTracer)
		}

		fmt.Printf("Tracer %s enabled\n", builder.name)
	}
	return nil
}

// SetTracers replaces the tracers enabled. To be called only from the emulation
// goroutine once the machine is running.
func (a *Apple2) SetTracers(names []string) error {
	factory := getTracerFactory()
	enabled := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || name == "none" || slices.Contains(enabled, name) {
			continue
		}
		if _, ok := factory[name]; !ok {
			return fmt.Errorf("unknown tracer %s", name)
		}
		enabled = append(enabled, name)
	}

	a.tracers = nil
	a.cpuTrace = false
	a.cpu.SetTrace(false)
	a.io.setTrace(false)
	a.io.setTraceRegistrations(false)
	a.io.setPanicNotImplemented(false)
	return setupTracers(a, strings.Join(enabled, ","))
}

func (a *Apple2) addTracer(tracer executionTracer) {
	tracer.connect(a)
	a.tracers = append(a.tracers, tracer)
}
