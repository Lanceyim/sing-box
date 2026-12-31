package tsubasa

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

var _ adapter.Outbound = (*Outbound)(nil)

type Outbound struct {
	outbound.Adapter
	logger log.ContextLogger
	client *relay.Client
}

func NewOutbound(
	ctx context.Context,
	router adapter.Router,
	logger log.ContextLogger,
	tag string,
	options option.TsubasaOutboundOptions,
) (adapter.Outbound, error) {
	if options.Transport != "" && options.Transport != "udp" {
		return nil, E.New("tsubasa: only UDP wire transport is supported")
	}

	servers, err := resolveServers(ctx, options)
	if err != nil {
		return nil, err
	}

	wireDialer, err := dialer.New(ctx, options.DialerOptions, false)
	if err != nil {
		return nil, E.Cause(err, "create wire dialer")
	}

	password, err := relay.Password(options.Password)
	if err != nil {
		return nil, E.Cause(err, "read password")
	}

	windowValue := options.Window
	if windowValue == "" {
		windowValue = "auto"
	}
	window, err := relay.ParseWindowIPTotal(windowValue)
	if err != nil {
		return nil, E.Cause(err, "parse window")
	}

	policyValue := options.Policy
	if policyValue == "" {
		policyValue = "auto"
	}
	policy, err := relay.ParsePolicy(policyValue)
	if err != nil {
		return nil, E.Cause(err, "parse policy")
	}

	hop, err := relay.ParseHop(options.Hop)
	if err != nil {
		return nil, E.Cause(err, "parse hop")
	}

	mtu := 1452
	if options.MaxWire != nil {
		mtu = *options.MaxWire
	}

	calibrate := true
	if options.Calibrate != nil {
		calibrate = *options.Calibrate
	}

	pmtu := true
	if options.PMTU != nil {
		pmtu = *options.PMTU
	}

	fecGen := 16
	if options.FECGen != nil {
		fecGen = *options.FECGen
	}

	fecTarget := 0.001
	if options.FECTarget != nil {
		fecTarget = *options.FECTarget
	}

	harq := true
	if options.HARQ != nil {
		harq = *options.HARQ
	}

	knock := true
	if options.Knock != nil {
		knock = *options.Knock
	}

	reorder := true
	if options.Reorder != nil {
		reorder = *options.Reorder
	}

	paths := 1
	if options.Paths != nil {
		paths = *options.Paths
	}

	keepalive := 15 * time.Second
	if options.Keepalive != nil {
		keepalive = time.Duration(*options.Keepalive)
	}

	report := time.Duration(options.Report)
	autotune := time.Duration(options.Autotune)

	cfg := relay.Config{
		Knock:   knock,
		PSK:     crypto.DerivePSK(password),
		Win:     window,
		MaxWire: mtu,
		Policy:  policy,

		Calibrate: calibrate,
		FEC: relay.FECConfig{
			Enabled:        options.FEC,
			MaxGen:         fecGen,
			MinRedundancy:  options.FECMin,
			ResidualTarget: fecTarget,
			HARQ:           harq,
		},

		CC:       options.CC,
		Measure:  report > 0 || options.CC || autotune > 0,
		Report:   report,
		Autotune: autotune,

		Obfs:       options.Obfs,
		ObfsPrefix: options.ObfsPrefix,
		Transport:  "udp",

		Reorder:      reorder,
		ReorderHold:  time.Duration(options.ReorderHold),
		ReorderDepth: options.ReorderDepth,

		Paths:   paths,
		Hop:     hop,
		NoRenew: options.NoRenew,
	}

	cfg.Calib.DiscoverMTU = pmtu

	if report > 0 {
		cfg.OnReport = func(message string) {
			logger.Info(message)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, E.Cause(err, "validate Tsubasa configuration")
	}

	cfg.WireDial = func(network, address string) (net.Conn, error) {
		if network != "udp" {
			return nil, E.New("tsubasa: unsupported wire network: ", network)
		}

		addrPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return nil, E.Cause(err, "parse wire address")
		}

		return wireDialer.DialContext(
			ctx,
			N.NetworkUDP,
			M.SocksaddrFromNetIP(addrPort),
		)
	}

	client := relay.NewStreamClient(servers, cfg, keepalive)

	return &Outbound{
		Adapter: outbound.NewAdapterWithDialerOptions(
			C.TypeTsubasa,
			tag,
			options.Network.Build(),
			options.DialerOptions,
		),
		logger: logger,
		client: client,
	}, nil
}

func resolveServers(
	ctx context.Context,
	options option.TsubasaOutboundOptions,
) ([]*net.UDPAddr, error) {
	hasSingle := options.Server != "" || options.ServerPort != 0
	hasMultiple := len(options.Servers) > 0

	if hasSingle && hasMultiple {
		return nil, errors.New("tsubasa: use either server/server_port or servers, not both")
	}

	var endpoints []string

	if hasMultiple {
		endpoints = append(endpoints, options.Servers...)
	} else {
		if options.Server == "" || options.ServerPort == 0 {
			return nil, errors.New("tsubasa: server and server_port are required")
		}
		endpoints = append(endpoints, net.JoinHostPort(
			options.Server,
			strconv.Itoa(int(options.ServerPort)),
		))
	}

	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	var dnsOptions adapter.DNSQueryOptions
	var dnsOptionsReady bool

	var servers []*net.UDPAddr

	for _, endpoint := range endpoints {
		host, portText, err := net.SplitHostPort(strings.TrimSpace(endpoint))
		if err != nil {
			return nil, E.Cause(err, "invalid server address ", endpoint)
		}
		if host == "" {
			return nil, E.New("tsubasa: empty server host")
		}

		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil || port == 0 {
			return nil, E.New("tsubasa: invalid server port: ", portText)
		}

		if ip, err := netip.ParseAddr(host); err == nil {
			servers = append(servers, net.UDPAddrFromAddrPort(
				netip.AddrPortFrom(ip, uint16(port)),
			))
			continue
		}

		if dnsRouter == nil {
			return nil, errors.New("tsubasa: DNS router is unavailable")
		}

		if !dnsOptionsReady {
			dnsOptions, err = dialer.NewDNSQueryOptions(
				ctx,
				options.DomainResolver,
				false,
			)
			if err != nil {
				return nil, E.Cause(err, "create server DNS options")
			}
			dnsOptionsReady = true
		}

		addresses, err := dnsRouter.Lookup(ctx, host, dnsOptions)
		if err != nil {
			return nil, E.Cause(err, "resolve Tsubasa server ", host)
		}
		if len(addresses) == 0 {
			return nil, fmt.Errorf("tsubasa: no addresses found for %s", host)
		}

		for _, address := range addresses {
			servers = append(servers, net.UDPAddrFromAddrPort(
				netip.AddrPortFrom(address, uint16(port)),
			))
		}
	}

	if len(servers) == 0 {
		return nil, errors.New("tsubasa: no server addresses")
	}

	return servers, nil
}

func (h *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		scope.Add(func() error {
			h.client.Wait()
			return nil
		})

	case adapter.StartStateStart:
		if err := h.client.Start(scope.Context()); err != nil {
			return E.Cause(err, "start Tsubasa client")
		}
	}
	return nil
}

func (h *Outbound) DialContext(
	ctx context.Context,
	network string,
	destination M.Socksaddr,
) (net.Conn, error) {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Outbound = h.Tag()
	metadata.Destination = destination

	switch N.NetworkName(network) {
	case N.NetworkTCP:
		h.logger.InfoContext(ctx, "Tsubasa TCP connection to ", destination)

		conn, err := h.client.OpenStream(destination.String())
		if err != nil {
			return nil, err
		}

		context.AfterFunc(ctx, func() {
			_ = conn.Close()
		})
		return conn, nil

	case N.NetworkUDP:
		h.logger.InfoContext(ctx, "Tsubasa UDP connection to ", destination)

		flow, err := h.client.OpenUDP(destination.String())
		if err != nil {
			return nil, err
		}

		packetConn := newDatagramPacketConn(flow, destination.String())
		context.AfterFunc(ctx, func() {
			_ = packetConn.Close()
		})

		return bufio.NewBindPacketConn(packetConn, destination), nil

	default:
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
}

func (h *Outbound) ListenPacket(
	ctx context.Context,
	destination M.Socksaddr,
) (net.PacketConn, error) {
	ctx, metadata := adapter.ExtendContext(ctx)
	metadata.Outbound = h.Tag()
	metadata.Destination = destination

	h.logger.InfoContext(ctx, "Tsubasa UDP packet connection to ", destination)

	flow, err := h.client.OpenUDP(destination.String())
	if err != nil {
		return nil, err
	}

	packetConn := newDatagramPacketConn(flow, destination.String())
	context.AfterFunc(ctx, func() {
		_ = packetConn.Close()
	})

	return packetConn, nil
}
