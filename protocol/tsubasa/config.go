package tsubasa

import (
	"fmt"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/sagernet/sing-box/option"
)

func buildRelayConfig(options option.TsubasaOutboundOptions) (relay.Config, time.Duration, error) {
	if options.Transport != "" && options.Transport != "udp" {
		return relay.Config{}, 0, fmt.Errorf(
			"tsubasa: unsupported transport %q: only udp is supported",
			options.Transport,
		)
	}

	password, err := relay.Password(options.Password)
	if err != nil {
		return relay.Config{}, 0, fmt.Errorf("tsubasa: password: %w", err)
	}

	window, err := relay.ParseWindowIPTotal(options.Window)
	if err != nil {
		return relay.Config{}, 0, fmt.Errorf("tsubasa: window: %w", err)
	}

	policy, err := relay.ParsePolicy(options.Policy)
	if err != nil {
		return relay.Config{}, 0, fmt.Errorf("tsubasa: policy: %w", err)
	}

	hop, err := relay.ParseHop(options.Hop)
	if err != nil {
		return relay.Config{}, 0, fmt.Errorf("tsubasa: hop: %w", err)
	}

	cfg := relay.Config{
		PSK:       crypto.DerivePSK(password),
		Win:       window,
		MaxWire:   1452,
		Policy:    policy,
		Calibrate: true,
		FEC: relay.FECConfig{
			MaxGen:         16,
			ResidualTarget: 0.001,
			HARQ:           true,
		},
		Measure:      options.CC || options.Report > 0 || options.Autotune > 0,
		CC:           options.CC,
		Report:       time.Duration(options.Report),
		Autotune:     time.Duration(options.Autotune),
		Obfs:         options.Obfs,
		ObfsPrefix:   options.ObfsPrefix,
		Transport:    "udp",
		Paths:        1,
		Knock:        true,
		Reorder:      true,
		ReorderHold:  time.Duration(options.ReorderHold),
		ReorderDepth: options.ReorderDepth,
		Hop:          hop,
		NoRenew:      options.NoRenew,
	}

	if options.MaxWire != nil {
		cfg.MaxWire = *options.MaxWire
	}
	if options.Calibrate != nil {
		cfg.Calibrate = *options.Calibrate
	}
	if options.PMTU != nil {
		cfg.Calib.DiscoverMTU = *options.PMTU
	} else {
		cfg.Calib.DiscoverMTU = true
	}
	if options.FEC {
		cfg.FEC.Enabled = true
	}
	if options.FECGen != nil {
		cfg.FEC.MaxGen = *options.FECGen
	}
	cfg.FEC.MinRedundancy = options.FECMin
	if options.FECTarget != nil {
		cfg.FEC.ResidualTarget = *options.FECTarget
	}
	if options.HARQ != nil {
		cfg.FEC.HARQ = *options.HARQ
	}
	if options.Paths != nil {
		cfg.Paths = *options.Paths
	}
	if options.Knock != nil {
		cfg.Knock = *options.Knock
	}
	if options.Reorder != nil {
		cfg.Reorder = *options.Reorder
	}

	keepalive := 15 * time.Second
	if options.Keepalive != nil {
		keepalive = time.Duration(*options.Keepalive)
	}

	if err := cfg.Validate(); err != nil {
		return relay.Config{}, 0, fmt.Errorf("tsubasa: invalid configuration: %w", err)
	}

	return cfg, keepalive, nil
}
