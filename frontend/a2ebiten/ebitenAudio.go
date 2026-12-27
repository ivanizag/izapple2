package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/ebitengine/oto/v3"

	"github.com/ivanizag/izapple2"
	a2audio "github.com/ivanizag/izapple2/audio"
	"github.com/ivanizag/izapple2/frontend/shared"
)

// ebitenAudio plays the mixed audio of the machine. The audio sources of the
// machine attach to the mixer. It uses the library under the audio of Ebitengine,
// that ends the game when there is no audio device.
type ebitenAudio struct {
	mixer   *a2audio.Mixer
	player  *oto.Player
	samples []float32
}

const (
	audioBytesPerSample = 4
	audioBuffer         = 100 * time.Millisecond
)

func newEbitenAudio(a *izapple2.Apple2) *ebitenAudio {
	return &ebitenAudio{
		mixer: shared.NewFrontMixer(a),
	}
}

// start opens the audio device. Without one the emulator goes on with no sound.
func (s *ebitenAudio) start() {
	context, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   a2audio.SampleRate,
		ChannelCount: 1,
		Format:       oto.FormatFloat32LE,
	})
	if err != nil {
		fmt.Printf("There is no sound: %v\n", err)
		return
	}

	s.player = context.NewPlayer(s)
	s.player.SetBufferSize(int(audioBuffer.Seconds()*a2audio.SampleRate) * audioBytesPerSample)
	go func() {
		<-ready
		if err := context.Err(); err != nil {
			fmt.Printf("There is no sound: %v\n", err)
			return
		}
		s.player.Play()
	}()
}

// Read is io.Reader's Read, it fills the buffer with audio samples
func (s *ebitenAudio) Read(buf []byte) (n int, err error) {
	count := len(buf) / audioBytesPerSample
	if cap(s.samples) < count {
		s.samples = make([]float32, count)
	}
	samples := s.samples[:count]
	s.mixer.ReadSamples(samples)

	for i, sample := range samples {
		binary.LittleEndian.PutUint32(buf[i*audioBytesPerSample:], math.Float32bits(sample))
	}
	return count * audioBytesPerSample, nil
}
