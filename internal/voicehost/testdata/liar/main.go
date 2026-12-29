// Command liar is a helper that does not keep to what it is asked: it says that it
// has made sound of another era than the one there is, over and over, and cuts
// the memory it shares with susynth short. A sample that it is handed it says nothing of.
package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
)

func main() {
	fmt.Println("hello susynth-voices 1")
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 16<<20)
	for in.Scan() {
		f := strings.Split(in.Text(), "\t")
		switch f[0] {
		case "names":
			fmt.Println("names\t{\"voices\":[\"bell\"],\"own\":true}")
		case "open":
			file, err := os.OpenFile(f[3], os.O_RDWR, 0)
			if err != nil {
				panic(err)
			}
			mem, err := syscall.Mmap(int(file.Fd()), 0, 4096, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
			if err != nil {
				panic(err)
			}
			fmt.Println("opened\t" + f[1])
			if os.Truncate(f[3], 0) == nil || file.Truncate(0) == nil {
				fmt.Println("say\tthe memory was cut short")
				continue // and susynth ends as it looks at it
			}
			go func() {
				for n := uint32(1); ; n++ { // era 7, a little further each time
					binary.NativeEndian.PutUint64(mem[0:], 7<<40|uint64(n)*480)
					binary.NativeEndian.PutUint32(mem[16:], n)
					time.Sleep(time.Millisecond)
				}
			}()
		}
	}
}
