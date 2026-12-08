package mpeg2

import (
	"reflect"
	"testing"

	"github.com/yapingcat/gomedia/go-codec"
)

func TestTSMuxerUpdatesPMTWhenStreamsAreAdded(t *testing.T) {
	tests := []struct {
		name    string
		initial uint8
		updated uint8
		next    uint8
	}{
		{name: "first version", initial: 0, updated: 1, next: 2},
		{name: "five-bit wrap", initial: 31, updated: 0, next: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := NewTSMuxer()
			video := mux.AddStream(TS_STREAM_H264)
			live := mux.AddStream(TS_STREAM_AAC)
			mux.pat.pmts[0].version_number = tt.initial

			var tables []*Pmt
			mux.OnPacket = func(packet []byte) {
				pid := uint16(packet[1]&0x1f)<<8 | uint16(packet[2])
				if pid != mux.pat.pmts[0].pid {
					return
				}
				offset := 5 + int(packet[4])
				table := NewPmt()
				if err := table.Decode(codec.NewBitStream(packet[offset:])); err != nil {
					t.Fatal(err)
				}
				tables = append(tables, table)
			}
			write := func(timestamp uint64) {
				t.Helper()
				if err := mux.Write(live, []byte{0x21, 0x10, 0x56}, timestamp, timestamp); err != nil {
					t.Fatal(err)
				}
			}
			expectPMT := func(timestamp uint64, version uint8, pids ...uint16) {
				t.Helper()
				tables = nil
				write(timestamp)
				if len(tables) != 1 {
					t.Fatalf("write at %d ms emitted %d PMTs, want one", timestamp, len(tables))
				}
				table := tables[0]
				if table.Version_number != version {
					t.Errorf("PMT version at %d ms = %d, want %d", timestamp, table.Version_number, version)
				}
				got := make([]uint16, 0, len(table.Streams))
				for _, stream := range table.Streams {
					got = append(got, stream.Elementary_PID)
				}
				if !reflect.DeepEqual(got, pids) {
					t.Errorf("PMT PIDs at %d ms = %v, want %v", timestamp, got, pids)
				}
			}

			expectPMT(0, tt.initial, video, live)
			vod := mux.AddStream(TS_STREAM_AAC)
			expectPMT(20, tt.updated, video, live, vod)

			tables = nil
			write(40)
			if len(tables) != 0 {
				t.Fatalf("write without a change emitted an early PMT")
			}
			expectPMT(421, tt.updated, video, live, vod)

			first := mux.AddStream(TS_STREAM_AAC)
			second := mux.AddStream(TS_STREAM_AAC)
			expectPMT(441, tt.next, video, live, vod, first, second)
		})
	}
}
