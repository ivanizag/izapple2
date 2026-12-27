package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"

	"github.com/ivanizag/izapple2"
	a2audio "github.com/ivanizag/izapple2/audio"
	"github.com/ivanizag/izapple2/frontend/shared"
)

// audioOutput plays the sound of the machine. The audio device is opened once
// and shared by all the machines, one after the other.
type audioOutput struct {
	player *oto.Player
	volume float64
	muted  bool

	mutex   sync.Mutex // The samples are read from the thread of the device
	mixer   *a2audio.Mixer
	samples []float32
}

const (
	audioBytesPerSample = 4
	audioBuffer         = 60 * time.Millisecond
)

// open starts the audio device. Without one there is no sound, and the emulator
// is still useful.
func (o *audioOutput) open() {
	context, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   a2audio.SampleRate,
		ChannelCount: 1,
		Format:       oto.FormatFloat32LE,
		BufferSize:   audioBuffer / 2,
	})
	if err != nil {
		fmt.Printf("There is no sound: %v\n", err)
		return
	}

	o.player = context.NewPlayer(o)
	o.player.SetBufferSize(int(audioBuffer.Seconds()*a2audio.SampleRate) * audioBytesPerSample)
	o.applyVolume()
	go func() {
		<-ready
		if err := context.Err(); err != nil {
			fmt.Printf("There is no sound: %v\n", err)
			return
		}
		o.player.Play()
	}()
}

// attach plays the sound of a machine, that has to be still off
func (o *audioOutput) attach(a *izapple2.Apple2) {
	mixer := shared.NewFrontMixer(a)

	o.mutex.Lock()
	defer o.mutex.Unlock()
	o.mixer = mixer
}

func (o *audioOutput) detach() {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	o.mixer = nil
}

// setClock adapts the sound to a change of the speed of the machine
func (o *audioOutput) setClock(clockMHz float64) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if o.mixer != nil {
		o.mixer.SetClock(clockMHz)
	}
}

func (o *audioOutput) setVolume(volume float64) {
	o.volume = max(min(volume, 1), 0)
	o.applyVolume()
}

func (o *audioOutput) setMuted(muted bool) {
	o.muted = muted
	o.applyVolume()
}

func (o *audioOutput) applyVolume() {
	if o.player == nil {
		return
	}
	if o.muted {
		o.player.SetVolume(0)
	} else {
		o.player.SetVolume(o.volume)
	}
}

// Read implements io.Reader for the audio device, that asks for samples
func (o *audioOutput) Read(buffer []byte) (int, error) {
	count := len(buffer) / audioBytesPerSample
	if cap(o.samples) < count {
		o.samples = make([]float32, count)
	}
	samples := o.samples[:count]

	o.mutex.Lock()
	if o.mixer != nil {
		o.mixer.ReadSamples(samples)
	} else {
		clear(samples)
	}
	o.mutex.Unlock()

	for i, sample := range samples {
		binary.LittleEndian.PutUint32(buffer[i*audioBytesPerSample:], math.Float32bits(sample))
	}
	return count * audioBytesPerSample, nil
}
