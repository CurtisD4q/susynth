//go:build linux

package midi

import (
	"testing"
	"unsafe"
)

func checkSeqSizes(t *testing.T) {
	if n := unsafe.Sizeof(seqClientInfo{}); n != 188 {
		t.Errorf("client info is %d bytes, want 188", n)
	}
	if n := unsafe.Sizeof(seqPortInfo{}); n != 168 {
		t.Errorf("port info is %d bytes, want 168", n)
	}
	if n := unsafe.Sizeof(seqSubscribe{}); n != 80 {
		t.Errorf("subscribe is %d bytes, want 80", n)
	}
	// the numbers alsa-lib uses, from <sound/asequencer.h>
	for name, c := range map[string][2]uintptr{
		"CLIENT_ID":         {seqIoc(iocRead, 0x01, 4), 0x80045301},
		"SET_CLIENT_INFO":   {seqIoc(iocWrite, 0x11, 188), 0x40bc5311},
		"CREATE_PORT":       {seqIoc(iocRead|iocWrite, 0x20, 168), 0xc0a85320},
		"SUBSCRIBE_PORT":    {seqIoc(iocWrite, 0x30, 80), 0x40505330},
		"QUERY_NEXT_CLIENT": {seqIoc(iocRead|iocWrite, 0x51, 188), 0xc0bc5351},
		"QUERY_NEXT_PORT":   {seqIoc(iocRead|iocWrite, 0x52, 168), 0xc0a85352},
	} {
		if c[0] != c[1] {
			t.Errorf("%s is %#x, want %#x", name, c[0], c[1])
		}
	}
}
