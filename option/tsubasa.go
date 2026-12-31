package option

import "github.com/sagernet/sing/common/json/badoption"

type TsubasaOutboundOptions struct {
    DialerOptions
    ServerOptions

    Servers  []string    `json:"servers,omitempty"`
    Password string      `json:"password"`
    Network  NetworkList `json:"network,omitempty"`

    Window    string `json:"window,omitempty"`
    MaxWire   *int   `json:"mtu,omitempty"`
    Policy    string `json:"policy,omitempty"`
    Calibrate *bool  `json:"calibrate,omitempty"`
    PMTU      *bool  `json:"pmtu,omitempty"`

    FEC       bool     `json:"fec,omitempty"`
    FECGen    *int     `json:"fec_gen,omitempty"`
    FECMin    int      `json:"fec_min,omitempty"`
    FECTarget *float64 `json:"fec_target,omitempty"`
    HARQ      *bool    `json:"harq,omitempty"`

    Obfs       bool   `json:"obfs,omitempty"`
    ObfsPrefix string `json:"obfs_prefix,omitempty"`

    Transport string `json:"transport,omitempty"`
    Paths     *int   `json:"paths,omitempty"`

    Knock        *bool             `json:"knock,omitempty"`
    Reorder      *bool             `json:"reorder,omitempty"`
    ReorderHold  badoption.Duration `json:"reorder_hold,omitempty"`
    ReorderDepth int               `json:"reorder_depth,omitempty"`

    CC       bool               `json:"cc,omitempty"`
    Report   badoption.Duration `json:"report,omitempty"`
    Autotune badoption.Duration `json:"autotune,omitempty"`

    Keepalive *badoption.Duration `json:"keepalive,omitempty"`
    Hop       string              `json:"hop,omitempty"`
    NoRenew   bool                `json:"no_renew,omitempty"`
}