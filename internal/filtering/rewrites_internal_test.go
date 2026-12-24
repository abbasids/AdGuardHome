package filtering

import (
	"net"
	"net/netip"
	"testing"

	"github.com/AdguardTeam/golibs/testutil"
	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TODO(e.burkov): All the tests in this file may and should me merged together.

func TestRewrites(t *testing.T) {
	d, _ := newForTest(t, nil, nil)
	t.Cleanup(d.Close)

	var (
		addr1v4 = netip.AddrFrom4([4]byte{1, 2, 3, 4})
		addr2v4 = netip.AddrFrom4([4]byte{1, 2, 3, 5})
		addr3v4 = netip.AddrFrom4([4]byte{1, 2, 3, 6})
		addr4v4 = netip.AddrFrom4([4]byte{1, 2, 3, 7})

		addr1v6 = netip.MustParseAddr("1:2:3::4")
		addr2v6 = netip.MustParseAddr("1234::5678")
	)

	d.conf.Rewrites = []*LegacyRewrite{{
		// This one and below are about CNAME, A and AAAA.
		Domain:  "somecname",
		Answer:  "somehost.com",
		Enabled: true,
	}, {
		Domain:  "somehost.com",
		Answer:  netip.IPv4Unspecified().String(),
		Enabled: true,
	}, {
		Domain:  "host.com",
		Answer:  addr1v4.String(),
		Enabled: true,
	}, {
		Domain:  "host.com",
		Answer:  addr2v4.String(),
		Enabled: true,
	}, {
		Domain:  "host.com",
		Answer:  addr1v6.String(),
		Enabled: true,
	}, {
		Domain:  "www.host.com",
		Answer:  "host.com",
		Enabled: true,
	}, {
		// This one is a wildcard.
		Domain:  "*.host.com",
		Answer:  addr2v4.String(),
		Enabled: true,
	}, {
		// This one and below are about wildcard overriding.
		Domain:  "a.host.com",
		Answer:  addr1v4.String(),
		Enabled: true,
	}, {
		// This one is about CNAME and wildcard interacting.
		Domain:  "*.host2.com",
		Answer:  "host.com",
		Enabled: true,
	}, {
		// This one and below are about 2 level CNAME.
		Domain:  "b.host.com",
		Answer:  "somecname",
		Enabled: true,
	}, {
		// This one and below are about 2 level CNAME and wildcard.
		Domain:  "b.host3.com",
		Answer:  "a.host3.com",
		Enabled: true,
	}, {
		Domain:  "a.host3.com",
		Answer:  "x.host.com",
		Enabled: true,
	}, {
		Domain:  "*.hostboth.com",
		Answer:  addr3v4.String(),
		Enabled: true,
	}, {
		Domain:  "*.hostboth.com",
		Answer:  addr2v6.String(),
		Enabled: true,
	}, {
		Domain:  "BIGHOST.COM",
		Answer:  addr4v4.String(),
		Enabled: true,
	}, {
		Domain:  "*.issue4016.com",
		Answer:  "sub.issue4016.com",
		Enabled: true,
	}, {
		Domain:  "*.sub.issue6226.com",
		Answer:  addr2v4.String(),
		Enabled: true,
	}, {
		Domain:  "*.issue6226.com",
		Answer:  addr1v4.String(),
		Enabled: true,
	}, {
		Domain:  "disabled.rewrite.test",
		Answer:  addr1v4.String(),
		Enabled: false,
	}}

	ctx := testutil.ContextWithTimeout(t, testTimeout)
	require.NoError(t, d.prepareRewrites(ctx))

	testCases := []struct {
		name       string
		host       string
		wantCName  string
		wantIPs    []netip.Addr
		wantReason Reason
		dtyp       uint16
	}{{
		name:       "not_filtered_not_found",
		host:       "hoost.com",
		wantCName:  "",
		wantIPs:    nil,
		wantReason: NotFilteredNotFound,
		dtyp:       dns.TypeA,
	}, {
		name:       "rewritten_a",
		host:       "www.host.com",
		wantCName:  "host.com",
		wantIPs:    []netip.Addr{addr1v4, addr2v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "rewritten_aaaa",
		host:       "www.host.com",
		wantCName:  "host.com",
		wantIPs:    []netip.Addr{addr1v6},
		wantReason: Rewritten,
		dtyp:       dns.TypeAAAA,
	}, {
		name:       "wildcard_match",
		host:       "abc.host.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr2v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "wildcard_override",
		host:       "a.host.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr1v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "wildcard_cname_interaction",
		host:       "www.host2.com",
		wantCName:  "host.com",
		wantIPs:    []netip.Addr{addr1v4, addr2v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "two_cnames",
		host:       "b.host.com",
		wantCName:  "somehost.com",
		wantIPs:    []netip.Addr{netip.IPv4Unspecified()},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "two_cnames_and_wildcard",
		host:       "b.host3.com",
		wantCName:  "x.host.com",
		wantIPs:    []netip.Addr{addr2v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "issue3343",
		host:       "www.hostboth.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr2v6},
		wantReason: Rewritten,
		dtyp:       dns.TypeAAAA,
	}, {
		name:       "issue3351",
		host:       "bighost.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr4v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "issue4008",
		host:       "somehost.com",
		wantCName:  "",
		wantIPs:    nil,
		wantReason: Rewritten,
		dtyp:       dns.TypeHTTPS,
	}, {
		name:       "issue4016",
		host:       "www.issue4016.com",
		wantCName:  "sub.issue4016.com",
		wantIPs:    nil,
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "issue4016_self",
		host:       "sub.issue4016.com",
		wantCName:  "",
		wantIPs:    nil,
		wantReason: NotFilteredNotFound,
		dtyp:       dns.TypeA,
	}, {
		name:       "issue6226",
		host:       "www.issue6226.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr1v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "issue6226_sub",
		host:       "www.sub.issue6226.com",
		wantCName:  "",
		wantIPs:    []netip.Addr{addr2v4},
		wantReason: Rewritten,
		dtyp:       dns.TypeA,
	}, {
		name:       "not_filtered_disabled_rewrite",
		host:       "disabled.rewrite.test",
		wantCName:  "",
		wantIPs:    nil,
		wantReason: NotFilteredNotFound,
		dtyp:       dns.TypeA,
	}}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := d.processRewrites(tc.host, tc.dtyp)
			require.Equalf(t, tc.wantReason, r.Reason, "got %s", r.Reason)

			if tc.wantCName != "" {
				assert.Equal(t, tc.wantCName, r.CanonName)
			}

			assert.Equal(t, tc.wantIPs, r.IPList)
		})
	}
}

func TestRewritesLevels(t *testing.T) {
	d, _ := newForTest(t, nil, nil)
	t.Cleanup(d.Close)
	// Exact host, wildcard L2, wildcard L3.
	d.conf.Rewrites = []*LegacyRewrite{{
		Domain:  "host.com",
		Answer:  "1.1.1.1",
		Type:    dns.TypeA,
		Enabled: true,
	}, {
		Domain:  "*.host.com",
		Answer:  "2.2.2.2",
		Type:    dns.TypeA,
		Enabled: true,
	}, {
		Domain:  "*.sub.host.com",
		Answer:  "3.3.3.3",
		Type:    dns.TypeA,
		Enabled: true,
	}}

	ctx := testutil.ContextWithTimeout(t, testTimeout)
	require.NoError(t, d.prepareRewrites(ctx))

	testCases := []struct {
		name string
		host string
		want net.IP
	}{{
		name: "exact_match",
		host: "host.com",
		want: net.IP{1, 1, 1, 1},
	}, {
		name: "l2_match",
		host: "sub.host.com",
		want: net.IP{2, 2, 2, 2},
	}, {
		name: "l3_match",
		host: "my.sub.host.com",
		want: net.IP{3, 3, 3, 3},
	}}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := d.processRewrites(tc.host, dns.TypeA)
			assert.Equal(t, Rewritten, r.Reason)
			require.Len(t, r.IPList, 1)
		})
	}
}

func TestRewritesExceptionCNAME(t *testing.T) {
	d, _ := newForTest(t, nil, nil)
	t.Cleanup(d.Close)
	// Wildcard and exception for a sub-domain.
	d.conf.Rewrites = []*LegacyRewrite{{
		Domain:  "*.host.com",
		Answer:  "2.2.2.2",
		Enabled: true,
	}, {
		Domain:  "sub.host.com",
		Answer:  "sub.host.com",
		Enabled: true,
	}, {
		Domain:  "*.sub.host.com",
		Answer:  "*.sub.host.com",
		Enabled: true,
	}}

	ctx := testutil.ContextWithTimeout(t, testTimeout)
	require.NoError(t, d.prepareRewrites(ctx))

	testCases := []struct {
		name string
		host string
		want netip.Addr
	}{{
		name: "match_subdomain",
		host: "my.host.com",
		want: netip.AddrFrom4([4]byte{2, 2, 2, 2}),
	}, {
		name: "exception_cname",
		host: "sub.host.com",
		want: netip.Addr{},
	}, {
		name: "exception_wildcard",
		host: "my.sub.host.com",
		want: netip.Addr{},
	}}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := d.processRewrites(tc.host, dns.TypeA)
			if tc.want == (netip.Addr{}) {
				assert.Equal(t, NotFilteredNotFound, r.Reason, "got %s", r.Reason)

				return
			}

			assert.Equal(t, Rewritten, r.Reason)
			require.Len(t, r.IPList, 1)
			assert.Equal(t, tc.want, r.IPList[0])
		})
	}
}

func TestRewritesExceptionIP(t *testing.T) {
	d, _ := newForTest(t, nil, nil)
	t.Cleanup(d.Close)
	// Exception for AAAA record.
	d.conf.Rewrites = []*LegacyRewrite{{
		Domain:  "host.com",
		Answer:  "1.2.3.4",
		Type:    dns.TypeA,
		Enabled: true,
	}, {
		Domain:  "host.com",
		Answer:  "AAAA",
		Type:    dns.TypeAAAA,
		Enabled: true,
	}, {
		Domain:  "host2.com",
		Answer:  "::1",
		Type:    dns.TypeAAAA,
		Enabled: true,
	}, {
		Domain:  "host2.com",
		Answer:  "A",
		Type:    dns.TypeA,
		Enabled: true,
	}, {
		Domain:  "host3.com",
		Answer:  "A",
		Type:    dns.TypeA,
		Enabled: true,
	}}

	ctx := testutil.ContextWithTimeout(t, testTimeout)
	require.NoError(t, d.prepareRewrites(ctx))

	testCases := []struct {
		name       string
		host       string
		want       []netip.Addr
		dtyp       uint16
		wantReason Reason
	}{{
		name:       "match_A",
		host:       "host.com",
		want:       []netip.Addr{netip.AddrFrom4([4]byte{1, 2, 3, 4})},
		dtyp:       dns.TypeA,
		wantReason: Rewritten,
	}, {
		name:       "exception_AAAA_host.com",
		host:       "host.com",
		want:       nil,
		dtyp:       dns.TypeAAAA,
		wantReason: NotFilteredNotFound,
	}, {
		name:       "exception_A_host2.com",
		host:       "host2.com",
		want:       nil,
		dtyp:       dns.TypeA,
		wantReason: NotFilteredNotFound,
	}, {
		name:       "match_AAAA_host2.com",
		host:       "host2.com",
		want:       []netip.Addr{netip.MustParseAddr("::1")},
		dtyp:       dns.TypeAAAA,
		wantReason: Rewritten,
	}, {
		name:       "exception_A_host3.com",
		host:       "host3.com",
		want:       nil,
		dtyp:       dns.TypeA,
		wantReason: NotFilteredNotFound,
	}, {
		name:       "match_AAAA_host3.com",
		host:       "host3.com",
		want:       nil,
		dtyp:       dns.TypeAAAA,
		wantReason: Rewritten,
	}}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "match_AAAA_host3.com" {
				t.SkipNow()
			}

			r := d.processRewrites(tc.host, tc.dtyp)
			assert.Equal(t, tc.want, r.IPList)
			assert.Equal(t, tc.wantReason, r.Reason)
		})
	}
}

func TestLegacyRewrite_trailingDot(t *testing.T) {
	t.Parallel()

	ip := "192.0.2.1"
	wantAddr := netip.MustParseAddr(ip)

	d, _ := newForTest(t, nil, nil)
	t.Cleanup(d.Close)

	d.conf.Rewrites = []*LegacyRewrite{{
		Domain:  "example.test.",
		Answer:  ip,
		Enabled: true,
	}, {
		Domain:  "*.example.test.",
		Answer:  ip,
		Enabled: true,
	}}

	ctx := testutil.ContextWithTimeout(t, testTimeout)
	require.NoError(t, d.prepareRewrites(ctx))

	testCases := []struct {
		name string
		host string
	}{{
		name: "match_domain",
		host: "example.test",
	}, {
		name: "match_subdomain",
		host: "sub.example.test",
	}}

	wantRes := Result{
		Reason: Rewritten,
		IPList: []netip.Addr{wantAddr},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := d.processRewrites(tc.host, dns.TypeA)
			assert.Equal(t, wantRes, r)
		})
	}
}

func TestRewrites_autoPTR(t *testing.T) {
	t.Parallel()

	d, _ := newForTest(t, &Config{
		RewritesEnabled: true,
		RewritesAutoPTR: true,
		Rewrites: []*LegacyRewrite{{
			Domain:  "nas.home.lan",
			Answer:  "192.168.1.50",
			Enabled: true,
		}, {
			Domain:  "plex.home.lan",
			Answer:  "192.168.1.50",
			Enabled: true,
		}, {
			Domain:  "NAS.HOME.LAN.",
			Answer:  "192.168.1.50",
			Enabled: true,
		}, {
			Domain:  "nas6.home.lan",
			Answer:  "fd00::50",
			Enabled: true,
		}, {
			Domain:  "*.apps.home.lan",
			Answer:  "192.168.1.60",
			Enabled: true,
		}, {
			Domain:  "disabled.home.lan",
			Answer:  "192.168.1.70",
			Enabled: false,
		}, {
			Domain:  "blocked.example",
			Answer:  "0.0.0.0",
			Enabled: true,
		}, {
			Domain:  "blocked6.example",
			Answer:  "::",
			Enabled: true,
		}, {
			Domain:  "alias.home.lan",
			Answer:  "nas.home.lan",
			Enabled: true,
		}, {
			Domain:  "except.home.lan",
			Answer:  "A",
			Enabled: true,
		}},
	}, nil)
	t.Cleanup(d.Close)

	t.Run("ipv4_multiple_deduped", func(t *testing.T) {
		r := d.processRewrites("50.1.168.192.in-addr.arpa", dns.TypePTR)
		require.Equal(t, Rewritten, r.Reason)
		require.NotNil(t, r.DNSRewriteResult)
		assert.Equal(t, dns.RcodeSuccess, r.DNSRewriteResult.RCode)
		assert.Equal(t, []any{"nas.home.lan", "plex.home.lan"}, r.DNSRewriteResult.Response[dns.TypePTR])
	})

	t.Run("ipv6_ptr", func(t *testing.T) {
		arpa := "0.5.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.d.f.ip6.arpa"
		r := d.processRewrites(arpa, dns.TypePTR)
		require.Equal(t, Rewritten, r.Reason)
		require.NotNil(t, r.DNSRewriteResult)
		assert.Equal(t, []any{"nas6.home.lan"}, r.DNSRewriteResult.Response[dns.TypePTR])
	})

	t.Run("wildcard_ignored", func(t *testing.T) {
		r := d.processRewrites("60.1.168.192.in-addr.arpa", dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, r.Reason)
	})

	t.Run("disabled_ignored", func(t *testing.T) {
		r := d.processRewrites("70.1.168.192.in-addr.arpa", dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, r.Reason)
	})

	t.Run("unspecified_ipv4_ignored", func(t *testing.T) {
		r := d.processRewrites("0.0.0.0.in-addr.arpa", dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, r.Reason)
	})

	t.Run("unspecified_ipv6_ignored", func(t *testing.T) {
		arpa := "0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.ip6.arpa"
		r := d.processRewrites(arpa, dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, r.Reason)
	})

	t.Run("unknown_ip_not_found", func(t *testing.T) {
		r := d.processRewrites("99.1.168.192.in-addr.arpa", dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, r.Reason)
	})

	t.Run("lookup_and_map", func(t *testing.T) {
		ip4 := netip.MustParseAddr("192.168.1.50")
		ip6 := netip.MustParseAddr("fd00::50")

		assert.Equal(t, []string{"nas.home.lan", "plex.home.lan"}, d.LookupRewritePTR(ip4))
		assert.Equal(t, []string{"nas6.home.lan"}, d.LookupRewritePTR(ip6))
		assert.Nil(t, d.LookupRewritePTR(netip.MustParseAddr("192.168.1.60")))

		wantMap := map[netip.Addr][]string{
			ip4: {"nas.home.lan", "plex.home.lan"},
			ip6: {"nas6.home.lan"},
		}
		assert.Equal(t, wantMap, d.RewritePTRMap())
	})

	t.Run("disabled_auto_ptr", func(t *testing.T) {
		dOff, _ := newForTest(t, &Config{
			RewritesEnabled: true,
			RewritesAutoPTR: false,
			Rewrites: []*LegacyRewrite{{
				Domain:  "nas.home.lan",
				Answer:  "192.168.1.50",
				Enabled: true,
			}},
		}, nil)
		t.Cleanup(dOff.Close)

		// Forward A rewrite still works.
		rA := dOff.processRewrites("nas.home.lan", dns.TypeA)
		assert.Equal(t, Rewritten, rA.Reason)

		// Auto-PTR is disabled.
		rPTR := dOff.processRewrites("50.1.168.192.in-addr.arpa", dns.TypePTR)
		assert.Equal(t, NotFilteredNotFound, rPTR.Reason)
		assert.Nil(t, dOff.LookupRewritePTR(netip.MustParseAddr("192.168.1.50")))
		assert.Empty(t, dOff.RewritePTRMap())
	})
}

