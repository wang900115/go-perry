// Command select_semantics demonstrates how Go's select statement really works:
// blocking, random choice among ready cases, default, nil channels,
// eager evaluation of case expressions, closed channels, priority, and break.
package main

import (
	"fmt"
	"time"
)

func main() {
	blockingAndTimeout()
	randomChoice()
	nonBlockingWithDefault()
	eagerEvaluation()
	nilChannelMerge()
	closedChannelIsAlwaysReady()
	prioritySelect()
	breakOnlyLeavesSelect()
}

// 1. select blocks until at least one case can proceed.
func blockingAndTimeout() {
	fmt.Println("== 1. Blocking and timeout ==")
	result := make(chan string)
	go func() {
		time.Sleep(50 * time.Millisecond)
		result <- "done"
	}()

	select {
	case v := <-result:
		fmt.Println("  received:", v)
	case <-time.After(time.Second):
		fmt.Println("  timeout")
	}

	slow := make(chan string) // nobody ever sends
	select {
	case v := <-slow:
		fmt.Println("  received:", v)
	case <-time.After(20 * time.Millisecond):
		fmt.Println("  timeout after 20ms (slow never sent)")
	}
}

// 2. When several cases are ready, one is chosen uniformly at random.
// Source order does NOT give priority.
func randomChoice() {
	fmt.Println("== 2. Random choice among ready cases ==")
	a := make(chan int, 1)
	b := make(chan int, 1)
	counts := map[string]int{}
	const rounds = 10000
	for range rounds {
		a <- 1
		b <- 1
		select {
		case <-a:
			counts["a"]++
			<-b // drain the other one
		case <-b:
			counts["b"]++
			<-a
		}
	}
	fmt.Printf("  a chosen %d times, b chosen %d times (out of %d)\n", counts["a"], counts["b"], rounds)
	fmt.Println("  both chosen roughly half the time:",
		counts["a"] > rounds*4/10 && counts["b"] > rounds*4/10)
}

// 3. default makes select non-blocking: try-send and try-receive.
func nonBlockingWithDefault() {
	fmt.Println("== 3. Non-blocking send/receive with default ==")
	queue := make(chan int, 2)
	for i := 1; i <= 3; i++ {
		select {
		case queue <- i:
			fmt.Printf("  enqueued %d\n", i)
		default:
			fmt.Printf("  queue full, dropped %d\n", i)
		}
	}
	for range 3 {
		select {
		case v := <-queue:
			fmt.Printf("  dequeued %d\n", v)
		default:
			fmt.Println("  queue empty")
		}
	}
}

// 4. On entry, every channel operand and every value to send is evaluated
// exactly once, in source order, even for cases that are not chosen.
func eagerEvaluation() {
	fmt.Println("== 4. All case expressions are evaluated first ==")
	ready := make(chan int, 1)
	ready <- 7
	never := make(chan int) // unbuffered, no receiver: never ready

	pick := func(name string, ch chan int) chan int {
		fmt.Println("  evaluating channel for", name)
		return ch
	}
	value := func() int {
		fmt.Println("  computing value to send (expensive!)")
		return 42
	}

	select {
	case v := <-pick("receive", ready):
		fmt.Println("  chose receive, got", v)
	case pick("send", never) <- value():
		fmt.Println("  chose send")
	}
}

// 5. A nil channel is never ready, so setting a channel variable to nil
// disables its case. This is the standard way to merge streams until all close.
func nilChannelMerge() {
	fmt.Println("== 5. nil channel disables a case (merge) ==")
	odds := make(chan int)
	evens := make(chan int)
	go func() {
		for _, v := range []int{1, 3, 5} {
			odds <- v
		}
		close(odds)
	}()
	go func() {
		for _, v := range []int{2, 4} {
			evens <- v
		}
		close(evens)
	}()

	sum, received := 0, 0
	for odds != nil || evens != nil {
		select {
		case v, ok := <-odds:
			if !ok {
				fmt.Println("  odds closed -> set to nil")
				odds = nil
				continue
			}
			sum += v
			received++
		case v, ok := <-evens:
			if !ok {
				fmt.Println("  evens closed -> set to nil")
				evens = nil
				continue
			}
			sum += v
			received++
		}
	}
	fmt.Printf("  received %d values, sum = %d\n", received, sum)
}

// 6. A closed channel is always ready to receive (zero value, ok=false).
// Forgetting to handle that turns a select loop into a busy loop.
func closedChannelIsAlwaysReady() {
	fmt.Println("== 6. Closed channel is always ready ==")
	done := make(chan struct{})
	close(done)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()

	doneHits, tickHits := 0, 0
	deadline := time.After(35 * time.Millisecond)
loop:
	for {
		select {
		case <-done: // BUG on purpose: never disabled, fires every iteration
			doneHits++
		case <-tick.C:
			tickHits++
		case <-deadline:
			break loop
		}
	}
	fmt.Println("  closed-channel case fired more than 1000 times:", doneHits > 1000)
	fmt.Println("  ticker still got a fair share:", tickHits >= 1)
}

// 7. To prioritize one channel, check it first in its own non-blocking select.
func prioritySelect() {
	fmt.Println("== 7. Priority with nested select ==")
	high := make(chan string, 3)
	low := make(chan string, 3)
	for i := 1; i <= 3; i++ {
		low <- fmt.Sprintf("low-%d", i)
		high <- fmt.Sprintf("high-%d", i)
	}

	var order []string
	for range 6 {
		select {
		case v := <-high:
			order = append(order, v)
			continue
		default:
		}
		select {
		case v := <-high:
			order = append(order, v)
		case v := <-low:
			order = append(order, v)
		}
	}
	fmt.Println("  order:", order)
}

// 8. break inside a select only leaves the select, not the enclosing for.
func breakOnlyLeavesSelect() {
	fmt.Println("== 8. break leaves the select, not the loop ==")
	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	ch <- 3
	close(ch)

	iterations := 0
	for i := 0; i < 5; i++ {
		iterations++
		select {
		case _, ok := <-ch:
			if !ok {
				break // only exits the select!
			}
		}
	}
	fmt.Println("  plain break: loop ran", iterations, "times")

	ch2 := make(chan int, 3)
	ch2 <- 1
	ch2 <- 2
	ch2 <- 3
	close(ch2)
	iterations = 0
recv:
	for i := 0; i < 5; i++ {
		iterations++
		select {
		case _, ok := <-ch2:
			if !ok {
				break recv
			}
		}
	}
	fmt.Println("  labeled break: loop ran", iterations, "times")
}
