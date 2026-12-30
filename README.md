# XMPlus · v1.2.0+traffic.1

This fork fixes a traffic counting error in [XMPlus v1.2.0](https://github.com/XMPlusDev/XMPlus/tree/v1.2.0).
It keeps upload and download bytes that arrive while the panel processes a report.

[Download the release](https://github.com/shayanfh/XMPlus/releases/tag/v1.2.0%2Btraffic.1) · [New server](#new-server) · [How the fix works](#how-the-fix-works)

## Update a running server

**Check your version first** with `/usr/local/XMPlus/XMPlus version`. This update targets working **v1.2.0** installations. It can downgrade a newer release.

Run the command as root in Bash on one Linux x86-64 server at a time. The restart briefly disconnects clients on every node using that service. Choose a quiet time, ideally just after a successful report.

```bash
s=$(curl -fsSL https://github.com/shayanfh/XMPlus/releases/download/v1.2.0%2Btraffic.1/update.sh) && bash -c "$s"
```

This shortcut runs the updater from this GitHub release. The [longer command](https://github.com/shayanfh/XMPlus/releases/tag/v1.2.0%2Btraffic.1) also verifies the updater's SHA-256 checksum before running it.

### Requirements

- The running systemd service must be `XMPlus.service`, using `/usr/local/XMPlus/XMPlus` with at least one listening TCP port. The program and its directory must belong to root and only root may write to them.
- Keep `/etc/XMPlus/config.yml` in place. The updater leaves the configuration, certificates and systemd service file alone. It needs standard Linux tools including `curl`, `gzip`, `sha256sum`, `flock` and `ss`.

### Backup and verification

1. The updater verifies the download and backs up the previous program to `/usr/local/XMPlus/.traffic-update.XXXXXXXX/XMPlus.original`. Save the exact path it prints.
2. It replaces only the executable, restarts XMPlus and checks the process, listening TCP ports and main configuration files. It skips the restart if this exact build is already installed.
3. If a check fails after replacement, it tries to restore the previous program and restart the service. If you see `Automatic recovery failed`, stop the rollout and check `journalctl -u XMPlus.service -n 50` on that server.

Verify the result on the updated server.

```bash
/usr/local/XMPlus/XMPlus version
systemctl is-active XMPlus.service
```

Expect `v1.2.0+traffic.1` and `active`. Before updating the next server, test a connection and compare a small transfer on an idle account with the panel over two reporting cycles. Allow for the node's traffic multiplier.

## New server

The updater stops on a clean server. The [release](https://github.com/shayanfh/XMPlus/releases/tag/v1.2.0%2Btraffic.1) includes the program for a manual installation. You will need your own panel URL, API key, node ID and any certificates or routing files required by your node.

<details>
<summary>Manual setup on a clean Linux x86-64 server with systemd</summary>

Run the following block as root in Bash on a clean host. It checks the archive before installing the program. It leaves the service stopped until you supply a configuration.

```bash
(
  set -euo pipefail
  [[ $EUID == 0 && $(uname -sm) == "Linux x86_64" && -d /run/systemd/system ]] || { echo "Requires root on Linux x86-64 with systemd." >&2; exit 1; }
  for path in /usr/local/XMPlus /etc/XMPlus /{etc,run,usr/lib,lib}/systemd/system/XMPlus.service; do
    if [[ -e "$path" || -L "$path" ]]; then echo "Existing path $path. Stopping." >&2; exit 1; fi
  done
  work=$(mktemp -d)
  trap 'rm -f -- "$work/XMPlus.gz" "$work/XMPlus"; rmdir -- "$work"' EXIT
  curl -qfsSL --proto '=https' --proto-redir '=https' -o "$work/XMPlus.gz" 'https://github.com/shayanfh/XMPlus/releases/download/v1.2.0%2Btraffic.1/XMPlus-linux-amd64.gz'
  echo "f946d9780bdff33697db05cace667723bc6dc68f1cf8633eca03673f9a2b0400  $work/XMPlus.gz" | sha256sum -c -
  gzip -dc "$work/XMPlus.gz" > "$work/XMPlus"
  mkdir -m 0755 /usr/local/XMPlus
  install -m 0755 "$work/XMPlus" /usr/local/XMPlus/XMPlus
  mkdir -m 0700 /etc/XMPlus
  /usr/local/XMPlus/XMPlus version
)
```

Create `/etc/XMPlus/config.yml` using the [configuration example](#configuration-example) below. Set `ApiHost`, `ApiKey` and `NodeID` for the new node. Keep the API key private. Set the certificate paths and install any files that your configuration uses, including `geoip.dat` and `geosite.dat` if your rules need them.

Create `/etc/systemd/system/XMPlus.service` with these contents.

```ini
[Unit]
Description=XMPlus
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/usr/local/XMPlus
ExecStart=/usr/local/XMPlus/XMPlus --config /etc/XMPlus/config.yml
Restart=on-failure
RestartSec=10s
LimitNOFILE=1000000

[Install]
WantedBy=multi-user.target
```

Once the config is ready, start the service and check the logs locally.

```bash
chmod 0600 /etc/XMPlus/config.yml &&
systemctl daemon-reload &&
systemctl enable --now XMPlus.service
systemctl status XMPlus.service --no-pager
```

Confirm that the node connects to the panel and a test client works. The manual setup already uses the fixed version.

</details>

## How the fix works

Suppose XMPlus reports 10 MB and another 2 MB arrive while it waits for the panel. The old controller reset the counter to zero when the reply arrived, so the extra 2 MB disappeared. The [controller](service/controller/controller.go) now subtracts only the 10 MB it sent. The next report includes the extra 2 MB. Upload and download counters are handled separately for each user.

The [traffic API](api/xmplus/xmplus.go) keeps the counters for another attempt when the request fails, the response cannot be parsed as JSON or the HTTP status is outside 200–299. This includes HTTP 400, which the old code could treat as a success.

The fix preserves the 60-second reporting interval and the panel's multipliers. It applies to future reports. It cannot recover previously missed usage.

### Limits

- If the panel stores a report but its reply gets lost, a retry can count the same bytes twice.
- In a local test, a panel returned HTTP 200 with `{"ret":0,"error":"test rejection"}`. XMPlus treated this as success and skipped the retry. Check that your panel returns an HTTP error for rejected reports.
- Usage waiting for the next report lives in memory and can be lost when the service restarts.

The [controller tests](service/controller/traffic_test.go) reproduce the loss of 492,180 bytes during a pending report. They also cover failed requests, separate accounts and idle intervals. The [API tests](api/xmplus/traffic_test.go) check accepted reports, HTTP errors and invalid JSON.

## Build and test from source

To reproduce the Linux x86-64 build, run these commands with Go 1.23.12 from the root of a checkout of the [tested source](https://github.com/shayanfh/XMPlus/tree/v1.2.0%2Btraffic.1).

```sh
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go test -trimpath -mod=readonly -vet=off -count=30 -run '^TestTraffic' ./api/xmplus ./service/controller
go build -trimpath -mod=readonly -buildvcs=false -ldflags='-s -w -buildid= -X github.com/XMPlusDev/XMPlus/cmd.version=v1.2.0+traffic.1' -o XMPlus .
./XMPlus version
```

The traffic tests passed 30 consecutive runs with Go vet disabled. The original controller and API model still have Go vet warnings. The full test suite also has a pre-existing compile error in the [certificate tests](utility/mylego/lego_test.go) because they use an older API.

## Configuration example

Adapt this example for a new node. Leave any working configuration in place during an update. The [sample file](files/config.yml) also shows how to configure several nodes.

```yaml
Log:
  Level: warning # Log level: none, error, warning, info, debug 
  AccessPath: # /etc/XMPlus/access.Log
  ErrorPath: # /etc/XMPlus/error.log
  DNSLog: false # false or true
  MaskAddress: half # half, full, quarter
DnsConfigPath:  #/etc/XMPlus/dns.json
RouteConfigPath: # /etc/XMPlus/route.json
InboundConfigPath: # /etc/XMPlus/inbound.json
OutboundConfigPath: # /etc/XMPlus/outbound.json
ConnectionConfig:
  Handshake: 8 
  ConnIdle: 300 
  UplinkOnly: 0 
  DownlinkOnly: 0 
  BufferSize: 64
Nodes:
  -
    ApiConfig:
      ApiHost: "https://panel.example.com"
      ApiKey: "REPLACE_WITH_YOUR_API_KEY"
      NodeID: 1 # Set this to your own node ID
      Timeout: 30 
      RuleListPath: # /etc/XMPlus/rulelist Path to local rulelist file
    ControllerConfig:
      EnableDNS: false # Use custom DNS config, Please ensure that you set the dns.json well
      DNSStrategy: AsIs # AsIs, UseIP, UseIPv4, UseIPv6
      CertConfig:
        Email: admin@example.com                    # Use your own email for certificate requests
        CertFile: /etc/XMPlus/node1.xmplus.dev.crt  # Required when Cert Mode is file
        KeyFile: /etc/XMPlus/node1.xmplus.dev.key   # Required when Cert Mode is file
        Provider: cloudflare                        # Required when Cert Mode is dns
        CertEnv:                                    # Required when Cert Mode is dns
          CLOUDFLARE_EMAIL:                         # Required when Cert Mode is dns
          CLOUDFLARE_API_KEY:                       # Required when Cert Mode is dns
      EnableFallback: false # Only support for Trojan and Vless
      FallBackConfigs:  # Support multiple fallbacks
        - SNI: # TLS SNI(Server Name Indication), Empty for any
          Alpn: # Alpn, Empty for any
          Path: # HTTP PATH, Empty for any
          Dest: 80 # Required, Destination of fallback, check https://xtls.github.io/config/features/fallback.html for details.
          ProxyProtocolVer: 0 # Send PROXY protocol version, 0 for disable
      IPLimit:
        Enable: false # Enable the global ip limit of a user 
        RedisNetwork: tcp # Redis protocol, tcp or unix
        RedisAddr: 127.0.0.1:6379 # Redis server address, or unix socket path
        RedisUsername: default # Redis username
        RedisPassword: YOURPASSWORD # Redis password
        RedisDB: 0 # Redis DB
        Timeout: 5 # Timeout for redis request
        Expiry: 60 # Expiry time (second) 
```

## XMPlus Panel Server configuration

### Network Settings

#### TCP
```
{
  "transport" : "tcp",
  "acceptProxyProtocol": false,
  "flow": "xtls-rprx-vision",
  "header": {
    "type": "none"
  },
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```
#### TCP + HTTP
```
{
  "transport" : "tcp",
  "acceptProxyProtocol": false,
  "header": {
    "type": "http",
    "request": {
      "path": "/xmplus",
      "headers": {
        "Host": ["www.baidu.com", "www.taobao.com", "www.cloudflare.com"]
      }
    }
  },
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```
####  WS
```
{
  "transport": "ws",
  "acceptProxyProtocol": false,
  "path": "/xmplus?ed=2560",
  "host": "hk1.xyz.com",
  "heartbeatperiod": 30,
  "custom_host": "fakedomain.com",
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```

####  GRPC
```
{
  "transport" : "grpc",
  "acceptProxyProtocol": false,
  "serviceName": "xmplus",
  "authority": "hk1.xyz.com",
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```


####  KCP
```
{
  "transport" : "kcp",
  "acceptProxyProtocol": false,
  "congestion": false,
  "header": {
    "type": "none"
  },
  "seed": "password",
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```

####  HTTPUPGRADE
```
{
  "transport" : "httpupgrade",
  "acceptProxyProtocol": false,
  "host": "hk1.xyz.com",
  "path": "/xmplus?ed=2560",
  "custom_host": "fakedomain.com",
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```

####  XHTTP / SPLITHTTP
```
{
  "transport" : "splithttp",
  "host": "hk1.xyz.com",
  "custom_host": "fakedomain.com",
  "path": "/",
  "noSSEHeader": false,
  "noGRPCHeader": true,
  "mode": "auto",
  "socketSettings" : {
    "useSocket" : false,
    "dialerProxy": "",
    "DomainStrategy": "asis",
    "tcpKeepAliveInterval": 0,
    "tcpUserTimeout": 0,
    "tcpMaxSeg": 0,
    "tcpWindowClamp": 0,
    "tcpKeepAliveIdle": 0,
    "TcpMptcp": false
  }
}
```

### Security Settings


#### TLS
```
{
  "serverName": "xmplus.dev",
  "rejectUnknownSni": false,
  "allowInsecure": false,
  "fingerprint": "chrome",
  "sni": "xmplus.dev",
  "curvepreferences": "X25519",
  "alpn": [
    "h2",
    "http/1.1"
  ]
}
```
#### REALITY

Generate a new key pair locally using `/usr/local/XMPlus/XMPlus x25519`. Keep your private key secret.

```
{
  "show" : false,
  "dest": "www.cloudflare.com:443",
  "privatekey" : "REPLACE_WITH_YOUR_PRIVATE_KEY",
  "minclientver":"",
  "maxclientver":"",
  "maxtimediff":0,
  "proxyprotocol":0,
  "shortids" : [
    "6ba85179e30d4fc2"
  ],
  "serverNames": [
    "www.cloudflare.com"
  ],
  "fingerprint": "chrome",
  "spiderx": "",
  "publickey": "REPLACE_WITH_YOUR_PUBLIC_KEY"
}
```
