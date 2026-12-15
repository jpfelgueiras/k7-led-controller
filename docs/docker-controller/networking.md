# Networking and firewall

## Interfaces

Use one host interface for home LAN/Ethernet and a separate host-managed Wi-Fi interface associated with the lamp AP. Configure Wi-Fi credentials and reconnection on the host. Docker host networking exposes the controller process to host routes; the container does not associate with Wi-Fi or change routing.

The web service requires a specific unicast HTTP_HOST assigned on the host. It binds exactly that address and HTTP_PORT; wildcard, unspecified, multicast and limited-broadcast binds are rejected. Reserve or stabilize the management-LAN address and firewall the port to intended clients.

Set K7_HOST, K7_PORT and optionally K7_BIND_IP to the lamp address, port and host Wi-Fi source address. Source binding is available when route selection needs an explicit Wi-Fi source. The application does not configure routes. Confirm the host route to the lamp uses Wi-Fi and the route to the management LAN retains Ethernet.

## Routing and overlap

The Ethernet default route must remain the home LAN/Internet route. The lamp Wi-Fi network must not install a competing default gateway or home DNS resolver. Do not enable IP forwarding, NAT or bridging between Wi-Fi and Ethernet.

If the lamp AP and home LAN use overlapping subnets, route selection can be ambiguous. Prefer changing the home subnet or configuring a dedicated isolated routing domain on the host with an explicit lamp route and source binding. Do not change host routing until a rollback path is available. Multiple lamps with identical AP addresses are outside this release scope.

## Firewall

Allow established outbound TCP to the configured lamp IP and port on the lamp Wi-Fi interface. Allow inbound web traffic only from the management LAN or configured reverse proxy. Keep the lamp AP isolated from the management network. Do not configure router port forwarding or public DNS for the controller.

Docker host networking means Docker does not provide per-container port publishing or bridge isolation. Enforce access on the host firewall and application bind address. An offline lamp must not prevent the web interface or local liveness endpoint from working.

## Proxy modes

Standalone mode serves HTTPS itself. The certificate must cover HTTP_HOST. Trusted-proxy mode requires explicit TRUSTED_PROXY_CIDRS and application authentication remains enabled. Forwarded metadata is trusted only from a configured peer, and the proxy must overwrite forwarded headers. Restrict backend access to those peers. For a proxy on the same host, prefer a loopback listener. When using a non-loopback listener, configure proxy peer ranges so the local health check is trusted.

Insecure-development mode is loopback-only HTTP with authentication and is not suitable for LAN service.

The release rehearsal used host networking inside an isolated Docker Desktop LinuxKit VM with HTTP and the simulated lamp bound to loopback. Prior simulator-only Linux veth checks exercised route selection, link loss/recovery and firewall fallback. These checks do not qualify native Debian/Ubuntu Ethernet/Wi-Fi routing or physical lamp access; verify the host's actual routes before deployment.
