package cli

import (
	"errors"
	"os"

	"github.com/agentferry/agentferry/engine/internal/access"
	"github.com/agentferry/agentferry/engine/internal/agent"
	"github.com/agentferry/agentferry/engine/internal/gateway"
	"github.com/agentferry/agentferry/engine/internal/library"
	"github.com/agentferry/agentferry/engine/internal/settings"
	fmt "github.com/agentferry/agentferry/engine/internal/termsafe/termfmt"
)

const lanUsage = `usage: agentferry lan [on|off|tunnels [on|off]|localkey [on|off]]
  Settings › Network and sharing › Share on local network, from a terminal (rael_tao
  on X: a server's gateway listened on [::] after sharing was turned off).
    agentferry lan          whether the gateway is shared, and where it listens
    agentferry lan on       other computers on this network reach it, with a gateway key
    agentferry lan off      only this computer reaches it: it listens on 127.0.0.1
    agentferry lan tunnels on|off
                        Advanced › Answer tunnels on this computer: a Cloudflare Tunnel,
                        Tailscale Funnel or ngrok to the gateway's port is answered with
                        a gateway key while sharing is off; it still listens on 127.0.0.1
    agentferry lan localkey on|off
                        Advanced › Require a key on this computer: apps on this computer
                        reach the gateway only with a key; every agent agentferry connected
                        is given it
  The agentferry serving the gateway moves at once. AGENTFERRY_ADDR, when set, is where it
  listens whatever is set here; in Docker, publish the port as -p 127.0.0.1:17625:17625
  to keep it on the host.`

func lanCmd(args []string) error {
	if len(args) > 0 && args[0] == "tunnels" {
		return tunnelsCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "localkey" {
		return localKeyCmd(args[1:])
	}
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			if err := access.ConfigureLAN(args[0] == "on", false); err != nil {
				return err
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

// tunnelsCmd turns Advanced › Answer tunnels on this computer on or off
// (settings.Tunnels), or says whether it is on.
func tunnelsCmd(args []string) error {
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			if err := settings.SetTunnels(args[0] == "on"); err != nil {
				return err
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

// localKeyCmd turns Advanced › Require a key on this computer on or off
// (settings.LocalKey, mrchi110108 on X), setting again every agent agentferry
// connected, or says whether it is on.
func localKeyCmd(args []string) error {
	if len(args) > 1 {
		return errors.New(lanUsage)
	}
	if len(args) == 1 {
		switch args[0] {
		case "on", "off":
			rekeyed, err := agent.SetKeyHere(args[0] == "on")
			if err != nil {
				return err
			}
			if err := library.KeyHereChanged(); err != nil {
				rekeyed = errors.Join(rekeyed, err)
			}
			if rekeyed != nil {
				fmt.Fprintf(os.Stderr, "some agents couldn't be given the key: %v; connect them again from agentferry\n", rekeyed)
			}
		case "status":
		default:
			return fmt.Errorf("unknown %q\n%s", args[0], lanUsage)
		}
	}
	return lanStatus()
}

func lanStatus() error {
	s := settings.Load()
	if s.LAN {
		fmt.Println("Share on local network: on")
	} else {
		fmt.Println("Share on local network: off")
	}
	if s.Tunnels {
		fmt.Println("Answer tunnels on this computer: on (a gateway key is required)")
	} else {
		fmt.Println("Answer tunnels on this computer: off")
	}
	if s.LocalKey {
		fmt.Println("Require a key on this computer: on")
	} else {
		fmt.Println("Require a key on this computer: off")
	}
	env := os.Getenv("AGENTFERRY_ADDR")
	if env != "" && gateway.OnNetwork() {
		fmt.Printf("AGENTFERRY_ADDR=%s has the gateway listen on the network whatever is set here: set it to 127.0.0.1:%s, or unset it, and restart agentferry to keep the gateway on this computer\n", env, gateway.Port())
	}
	if l, ok := gateway.ReadListening(); ok {
		fmt.Printf("the gateway listens on %s (%s, pid %d)\n", l.Addr, l.Serves, l.Pid)
	} else {
		fmt.Println("no agentferry serves the gateway now")
	}
	return nil
}
