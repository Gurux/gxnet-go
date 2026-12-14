See An [Gurux](http://www.gurux.org/ "Gurux") for an overview.

Join the Gurux Community or follow [@Gurux](https://twitter.com/guruxorg "@Gurux") for project updates.

With gurux.net component you can send data easily syncronously or asyncronously using TCP or UDP connection.

Open Source `gxnet` media component, made by Gurux Ltd, is a part of GXMedias set of media components, which programming interfaces help you implement communication by chosen connection type. 
For more info check out [Gurux](http://www.gurux.org/ "Gurux").

We are updating documentation on Gurux web page. 

If you have problems you can ask your questions in Gurux [Forum](http://www.gurux.org/forum).

You can get source codes from http://www.github.com/gurux or add reference to your project:

For complete API documentation refer to the GoDoc site
(https://pkg.go.dev/github.com/Gurux/gxnet-go/v2) or browse the example in the
`example/` subdirectory.

Installation
============

```go
go get github.com/Gurux/gxnet-go/v2
```

Quick start
=========================== 
Before use you must set following settings:
* HostName
* Port
* Protocol

It is also good to add listener to listen following events.
* SetOnError
* SetOnReceived
* SetOnMediaStateChange

```go
media := gxnet.NewGXNet(gxnet.NetworkTypeTCP, "127.0.0.1", 4059)
if err := media.Open(); err != nil { return err }
defer media.Close()
```

Data is send with send command:

```go
media.Send("Hello World!", "")
```
In default mode received data is coming as asynchronously from OnReceived event.
Event listener is added like this:
```go
media.SetOnReceived(func(m gxcommon.Media, e gxcommon.ReceiveEventArgs) {
	fmt.Printf("Async data: %s\n", e.String())
})

```

Data can be also send as syncronous if needed.

```go
scope := media.BeginSynchronous()
defer scope.Close()
err := media.Send("Hello World!\n", "")
if err != nil {
    fmt.Fprintln(os.Stderr, "error:", err)
    return
}
r := gxcommon.NewReceiveParameters[string]()
r.EOP = "\n"
r.WaitTime = 5000
r.Count = 0
ret, err := media.Receive(r)
if err != nil {
    fmt.Fprintln(os.Stderr, "error returned:", err)
    return
}
if ret {
    fmt.Printf("Sync data: %s\n", r.Reply)
}
```

## Version 2

Import `github.com/Gurux/gxnet-go/v2` and `github.com/Gurux/gxcommon-go/v2` together.
To use TLS set TLS to a Go tls.Config before opening TCP. A client verifies the hostname and configured roots. A server needs a certificate or certificate provider. Configure TLS independently of serialized endpoint settings.

Set Server for listening mode. Limit concurrent TCP sessions with MaxClientCount. ClientTimeout bounds idle reads. SetClientTimeout overrides the current deadline for one peer. ClientCounters snapshots traffic for that session. Callbacks for distinct peers may run concurrently. A slow reader or writer does not own another client's write gate.

Use Attach(address) to run a synchronous exchange on one TCP client. UDP callback framing tracks up to 128 senders with at most 64 KiB of unread data each. A buffered UDP exchange selects the first sender. Call ResetSynchronousBuffer before switching senders.
