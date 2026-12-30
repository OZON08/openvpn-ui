# OpenVPN UI

> **Security-hardened fork of [d3vilh/openvpn-ui](https://github.com/d3vilh/openvpn-ui),
> maintained by [OZON08](https://github.com/OZON08).** Critical/high vulnerabilities
> fixed, dependencies updated, build reliability improved, plus new features such as
> long-term user monitoring with optional InfluxDB v3 export. All changes are tracked
> in [CHANGELOG.md](CHANGELOG.md); upcoming work is sketched in [ROADMAP.md](ROADMAP.md).
>
> For upstream feature requests and non-security bugs, please refer to the
> [original repository](https://github.com/d3vilh/openvpn-ui).

OpenVPN server web administration interface.

Quick to deploy and easy to use, makes work with small OpenVPN environments a breeze.

<img src="https://raw.githubusercontent.com/OZON08/openvpn-ui/main/docs/images/OpenVPN-UI-Home.png" alt="Openvpn-ui home screen"/>

[![latest version](https://img.shields.io/github/v/release/OZON08/openvpn-ui?color=%2344cc11&label=LATEST%20RELEASE&style=flat-square&logo=Github)](https://github.com/OZON08/openvpn-ui/releases/latest) [![Docker Image Version (tag latest semver)](https://img.shields.io/docker/v/ozon08/openvpn-ui/latest?logo=docker&label=DOCKER%20IMAGE&color=%2344cc11&style=flat-square&logoColor=white)](https://hub.docker.com/r/ozon08/openvpn-ui) ![Docker Image Size (tag)](https://img.shields.io/docker/image-size/ozon08/openvpn-ui/latest?logo=Docker&color=%2344cc11&label=IMAGE%20SIZE&style=flat-square&logoColor=white)

[![latest version](https://img.shields.io/github/v/release/OZON08/openvpn-server?color=%2344cc11&label=OpenVPN-SERVER&style=flat-square&logo=Github)](https://github.com/OZON08/openvpn-server)  [![Docker Image Version (tag latest semver)](https://img.shields.io/docker/v/ozon08/openvpn-server/latest?style=flat-square&logo=docker&logoColor=white&label=OpenVPN-SERVER%20IMAGE&color=%2344cc11)](https://hub.docker.com/r/ozon08/openvpn-server)

## Features

* Status page that shows server statistics and list of connected clients
* Supports OpenVPN **tunnel**(`dev tun`) or **bridge**(`dev tap`) server configurations
* Easy to **generate**, **download**, **renew**, **revoke**, **delete** and **view** client certificates
* Client can have secret **passphrase** and **static IP** assigned during client certificate generation
* [IP ranges](#ip-ranges) with names, for example for family, devices and guests, to pick a free static IP from. The static IP of a client can be changed later
* [Access rights for each range](#access-rights-of-a-range): home network and internet, only the home network, or only the internet
* The key of the certificate authority can lie in [a container of its own](#ca-key-in-a-container-of-its-own) without a network, where the web interface cannot read it, or [on another machine](#ca-key-on-another-machine)
* Two factor authentication (**[2FA/MFA](https://github.com/OZON08/openvpn-ui#two-factor-authentication-2fa)**) support for VPN connections
* [Two-factor authentication for the login to the UI](#two-factor-authentication-for-the-login), with an authenticator app or codes by email, optional or required for all users
* [Login with OpenID Connect](#login-with-openid-connect), for example with Authelia, without a stored password
* **Change predefined EasyRSA vars** including certificates and CRL expiration time
* **Maintain EasyRSA PKI infrastructure** (init, build-ca, gen-dh, build-crl, gen-ta, revoke)
* Change OpenVPN Server configuration via web interface
* Easy to preview OpenVPN Server logs
* Restart OpenVPN Server and OpenVPN UI from web interface
* **OpenVPN-UI users management**. Administrators have full access; regular users see only their own assigned certificates and log lines.
* **Per-user certificate scoping**. Administrators assign certificates to users via the Profile page. Non-admin users can only download and see their own assigned certificates. Log output is filtered to lines matching their assigned certificate CNs only.
* OpenVPN-UI Admin user and password can be passed via environment variables to container
* Updated infrastructure:
  * Alpine Linux as fastest and secure base image
  * GoLang 1.27.5
  * Beego 2.3.10
  * Easy-rsa 3.X
  * Openssl 3.X
  * Made for the OpenVPN 2.7 server of `openvpn-server`
    * Compatible OpenVPN Server images can be found on Docker Hub - [OZON08/openvpn-server:latest](https://hub.docker.com/r/OZON08/openvpn-server)
    * As well as Openvpn-UI itself - [OZON08/openvpn-ui:latest](https://hub.docker.com/r/OZON08/openvpn-ui)
* Support any architecture, ready images for AMD64 and ARM [available on Docker Hub](https://hub.docker.com/r/OZON08/openvpn-ui).

Part of following projects:
* [Openvpn-aws](https://github.com/d3vilh/openvpn-aws) OpenVPN and OpenVPN-UI for any Cloud, VM or x86 bare metal server.
* [Raspberry-gateway](https://github.com/d3vilh/raspberry-gateway) simple yet powerful home gateway environment with Pi-Hole +Unbound, VPN, Torrent client and Internet monitoring, all managed by Portainer.

## Installation
For the best experience, it is recommended to deploy it within a Docker environment consisting of two distinct containers:
 - The [`OZON08/openvpn-server`](https://github.com/OZON08/openvpn-server) Back-End container (openvpn) for running OpenVPN server.
 - OpenVPN UI Front-End container (openvpn-ui) for efficient management of the OpenVPN server environment.

However it works fine as standalone application with standalone OpenVPN server as well.
### Intel x86 and AMD64 platforms
You can run both containers from the official [openvpn-server](https://github.com/OZON08/openvpn-server) repository with its `docker-compose.yml`.
It includes all the files in its main directory. 

For automated installation on baremetal x86-64 servers, Cloud or VM installation, please use [openvpn-aws](https://github.com/d3vilh/openvpn-aws) project.
It, as well, includes all the necessary scripts for easy installation of OpenVPN-UI and OpenVPN server on any x86-64 platform.

### Raspberry-pi and other ARM platforms
For Raspberry-Pi and other ARM devices, consider [Raspberry-Gateway](https://github.com/d3vilh/raspberry-gateway) project.
It has all the necessary scripts for easy installation and lot of additional features.

You can run both containers from the [openvpn-server](https://github.com/OZON08/openvpn-server) repository as well (use `docker-compose.yml`).
It includes all the files in its main directory, as well. 

### Manual installation

  <details>
    <summary>With Docker-compose</summary>

#### Running this image with `docker-compose.yml` file

Before the first start, create the files that are mounted singly: `touch server.conf`. Keep `restart: always`, because the restart buttons end the process and rely on it. The web process runs with UID and GID 61195, and does not need `privileged` or `docker.sock`.

A container with `network_mode: service:openvpn` loses its network when `openvpn` restarts, so restart it afterwards. `OPENVPN_MI_GID` must not be 61195, and no host account should use UID or GID 61195.

```yaml
    openvpn-ui:
       container_name: openvpn-ui
       image: ozon08/openvpn-ui:0.13
       environment:
           - OPENVPN_ADMIN_USERNAME={{ ovpnui_user }}
           - OPENVPN_ADMIN_PASSWORD={{ ovpnui_password }}
       ports:
           - "8080:8080/tcp"
       volumes:
           - ./server.conf:/etc/openvpn/server.conf
           - ./config:/etc/openvpn/config
           - ./clients:/etc/openvpn/clients
           - ./staticclients:/etc/openvpn/staticclients
           - ./pki:/etc/openvpn/pki
           - ./run:/etc/openvpn/run
           - ./log:/etc/openvpn/log:ro
           - ./log:/var/log/openvpn:ro
           - ./db:/opt/openvpn-ui/db
           - ./pki:/usr/share/easy-rsa/pki
       restart: always
```
---

You can also couple OpenVPN-UI with recommended [OZON08/openvpn-server](https://github.com/OZON08/openvpn-server) image and here is updated `docker-compose.yml` for it:

```yaml
---
services:
    openvpn:
       container_name: openvpn
       image: ozon08/openvpn-server:0.7
       ports: 
          - "1194:1194/udp"
       environment:
           TRUST_SUB: 10.0.70.0/24
           GUEST_SUB: 10.0.71.0/24
           HOME_SUB: 192.168.88.0/24
       volumes:
           - ./pki:/etc/openvpn/pki
           - ./clients:/etc/openvpn/clients
           - ./config:/etc/openvpn/config
           - ./staticclients:/etc/openvpn/staticclients
           - ./log:/var/log/openvpn
           - ./fw-rules.sh:/opt/app/fw-rules.sh
           - ./server.conf:/etc/openvpn/server.conf
           - ./run:/etc/openvpn/run
       cap_add:
           - NET_ADMIN
       devices:
           - /dev/net/tun:/dev/net/tun
       sysctls:
           net.ipv4.ip_forward: "1"
       restart: always

    openvpn-ui:
       container_name: openvpn-ui
       image: ozon08/openvpn-ui:0.13
       environment:
           - OPENVPN_ADMIN_USERNAME=admin
           - OPENVPN_ADMIN_PASSWORD=gagaZush
       ports:
           - "8080:8080/tcp"
       volumes:
           - ./server.conf:/etc/openvpn/server.conf
           - ./config:/etc/openvpn/config
           - ./clients:/etc/openvpn/clients
           - ./staticclients:/etc/openvpn/staticclients
           - ./pki:/etc/openvpn/pki
           - ./run:/etc/openvpn/run
           - ./log:/etc/openvpn/log:ro
           - ./log:/var/log/openvpn:ro
           - ./db:/opt/openvpn-ui/db
           - ./pki:/usr/share/easy-rsa/pki
       restart: always
``` 

<details>
  <summary>If you start this compose file with volumes listed above (click to see detail)</summary>

You have to run these commands before starting:

```shell
mkdir -p /var/data/d3openvpn # change it as you needed
cd /var/data/d3openvpn

git clone https://github.com/OZON08/openvpn-server . # or download the zip file from GitHub if you don't have git installed

sudo docker compose -f docker-compose.yml up -d
```
or
```shell
mkdir -p /var/data/d3openvpn # change it as you needed
cd /var/data/d3openvpn

mkdir -p ./config
wget https://raw.githubusercontent.com/OZON08/openvpn-server/refs/heads/main/server.conf -O server.conf
wget https://raw.githubusercontent.com/OZON08/openvpn-server/refs/heads/main/config/easy-rsa.vars -O config/easy-rsa.vars
wget https://raw.githubusercontent.com/OZON08/openvpn-server/refs/heads/main/config/client.conf -O config/client.conf
echo "" > ./fw-rules.sh

sudo docker compose -f docker-compose.yml up -d
```
</details>

**Where:** 
* `TRUST_SUB` is Trusted subnet, from which OpenVPN server will assign IPs to trusted clients (default subnet for all clients)
* `GUEST_SUB` is Gusets subnet for clients with internet access only
* `HOME_SUB` is subnet where the VPN server is located, thru which you get internet access to the clients with MASQUERADE
* `fw-rules.sh` is bash file with additional firewall rules you would like to apply during container start

`docker_entrypoint.sh` will apply following Firewall rules:
```shell
IPT MASQ Chains:
MASQUERADE  all  --  ip-10-0-70-0.ec2.internal/24  anywhere
MASQUERADE  all  --  ip-10-0-71-0.ec2.internal/24  anywhere
IPT FWD Chains:
       0        0 DROP       1    --  *      *       10.0.71.0/24         0.0.0.0/0            icmptype 8
       0        0 DROP       1    --  *      *       10.0.71.0/24         0.0.0.0/0            icmptype 0
       0        0 DROP       0    --  *      *       10.0.71.0/24         192.168.88.0/24
``` 
Here is possible content of `fw-rules.sh` file to apply additional rules:
```shell
~/openvpn-server $ cat fw-rules.sh
iptables -A FORWARD -s 10.0.70.88 -d 10.0.70.77 -j DROP
iptables -A FORWARD -d 10.0.70.77 -s 10.0.70.88 -j DROP
```

  </details>

  <details>
    <summary>With Dockerfile</summary>

#### Software bill of materials

Images have an SBOM in SPDX format and a provenance record attached. Show the package list with:

```shell
docker buildx imagetools inspect ozon08/openvpn-ui:0.13 --format '{{ json .SBOM }}'
```

#### Run this image using the Dockerfile

Run the OpenVPN-UI image
```shell
docker run \
-v /home/pi/openvpn/server.conf:/etc/openvpn/server.conf \
-v /home/pi/openvpn/config:/etc/openvpn/config \
-v /home/pi/openvpn/clients:/etc/openvpn/clients \
-v /home/pi/openvpn/staticclients:/etc/openvpn/staticclients \
-v /home/pi/openvpn/pki:/etc/openvpn/pki \
-v /home/pi/openvpn/run:/etc/openvpn/run \
-v /home/pi/openvpn/log:/etc/openvpn/log:ro \
-v /home/pi/openvpn/db:/opt/openvpn-ui/db \
-v /home/pi/openvpn/pki:/usr/share/easy-rsa/pki \
-v /home/pi/openvpn/log:/var/log/openvpn:ro \
-e OPENVPN_ADMIN_USERNAME='admin' \
-e OPENVPN_ADMIN_PASSWORD='gagaZush' \
-p 8080:8080/tcp \
ozon08/openvpn-ui:0.13
```

Run the OpenVPN Server image:
```shell
git clone https://github.com/OZON08/openvpn-server ~/openvpn-server && \
cd ~/openvpn-server/ && \
docker run  --interactive --tty --rm \
  --name=openvpn-server \
  --cap-add=NET_ADMIN \
  -p 1194:1194/udp \
  -e TRUST_SUB=10.0.70.0/24 \
  -e GUEST_SUB=10.0.71.0/24 \
  -e HOME_SUB=192.168.88.0/24 \
  -v ./pki:/etc/openvpn/pki \
  -v ./clients:/etc/openvpn/clients \
  -v ./config:/etc/openvpn/config \
  -v ./staticclients:/etc/openvpn/staticclients \
  -v ./log:/var/log/openvpn \
  -v ./fw-rules.sh:/opt/app/fw-rules.sh \
  -v ./server.conf:/etc/openvpn/server.conf \
  -v ./run:/etc/openvpn/run \
  --device /dev/net/tun --sysctl net.ipv4.ip_forward=1 ozon08/openvpn-server:0.7
```
  </details>

  <details>
    <summary>Building own image</summary>

#### Building own image
##### Prerequisites
As prerequisite, you need to have Docker and GoLang to be installed and running:
```
sudo apt-get install docker.io -y
sudo systemctl restart docker
```

To install Golang go to [https://go.dev/dl](https://go.dev/dl/) and copy download URL for Go1.20.X version of your arch and follow the instructions below.

Example for ARM64:

```shell
wget https://golang.org/dl/go1.20.linux-arm64.tar.gz
sudo tar -C /usr/local -xzf go1.20.linux-arm64.tar.gz
echo "export PATH=$PATH:/usr/local/go/bin" >> /etc/profile
source /etc/profile
go version 
```

##### Building the image
To build the OpenVPN-UI image:
```shell
cd build; ./build_openvpn-ui.sh
```
The new image will have `openvpn-ui` name.

  </details>

  <details>
    <summary>Standalone installation</summary>

#### Standalone installation without docker and docker-compose

If you have your OpenVPN server up and running on the same host, you can install OpenVPN-UI as standalone application.
For this you need to have GoLang installed on your host to build all the necessary binaries on the server itself.

To make installation easier, version 0.9.5 now includes a [`standalone-install.sh`](https://github.com/OZON08/openvpn-ui/blob/e2f452d2872a022147f8c58213fa4306f61e65e8/build/standalone-install.sh) script. This script helps you step by step, starting with downloading and installing GoLang, and ending with building the binaries.

At the moment script supports Debian based systems only.

Here is installation process example:
```bash
superdude@bookworm64:~/build/openvpn-ui/build$ ./standalone-install.sh
This script will install OpenVPN-UI and all the dependencies on your local environment. No containers will be used.
Do you want to continue? (y/n)y
Golang version 1.21 is not installed.
Would you like to install it? (y/n) y
--2024-02-20 16:37:47--  https://golang.org/dl/go1.21.5.linux-amd64.tar.gz
go1.21.5.linux-amd64.tar.gz      100%[========================================================>]  63.53M  3.01MB/s    in 20s
2024-02-20 16:38:08 (3.23 MB/s) - 'go1.21.5.linux-amd64.tar.gz' saved [66618285/66618285]
Would you like to run apt-get update? (y/n) y
Updating current environment with apt-get update
[sudo] password for superdude:
No VM guests are running outdated hypervisor (qemu) binaries on this host.
Would you like to download all necessary Go modules? (y/n) y
Downloading all Go modules (go mod download)
Would you like to install Beego v2? (y/n) y
Installing BeeGo v2
go: downloading github.com/beego/bee/v2 v2.0.2-0.20230830024958-01d397161933
go: downloading github.com/matttproud/golang_protobuf_extensions v1.0.4
Would you like to build OpenVPN-UI and install qrencode? (y/n) y
Installing OpenVPN-UI and qrencode
Cloning qrencode into build directory
Cloning into 'qrencode'...
remote: Enumerating objects: 35, done.
Resolving deltas: 100% (8/8), done.
Building and packing OpenVPN-UI
2024/02/20 17:15:07 INFO     ▶ 0001 Getting bee latest version...
2024/02/20 17:15:08 INFO     ▶ 0002 Your bee are up to date
______
| ___ \
| |_/ /  ___   ___
| ___ \ / _ \ / _ \
| |_/ /|  __/|  __/
\____/  \___| \___| v2.1.0
2024/02/20 17:20:55 SUCCESS  ▶ 0004 Build Successful!
2024/02/20 17:21:02 SUCCESS  ▶ 0009 Application packed!
Building qrencode
Moving qrencode to GOPATH
All done.
superdude@bookworm64:~/build/openvpn-ui/build$ 
```
After build and installation is complete:
1. Put archive `openvpn-ui.tar.gz` with binaries to the desired directory where you would like to run OpenVPN-UI from.
2. Uncompress it with `tar -xzf openvpn-ui.tar.gz`.
3. Double check openvpn-ui binary has +x permissions for your user.
4. Create `db` directory in the same directory where `openvpn-ui` binary is located.
5. Update `OpenVpnPath` and `EasyRsaPath` with real location of your OpenVPN server config (`/etc/openvpn`) and EasyRSA (`/usr/share/easy-rsa`) in main application config file - `./conf/app.conf` file. 
6. Set `EnableAdmin = false` and `RunMode = prod` in the same file, if you don't need to run BeeGo in development mode and don't need BeeGo admin console to run (in most cases you don't need it).
7. On the first run set `OPENVPN_ADMIN_USERNAME` and `OPENVPN_ADMIN_PASSWORD` environment variables to create admin user with secret password:

   These values only apply when the database is created. Later changes to them have no effect, so change the password on the Profile page. Without a password the administrator cannot log in with one. Then set both variables and start again.
```bash
export OPENVPN_ADMIN_USERNAME=admin
export OPENVPN_ADMIN_PASSWORD=$3kR3tPa$Sw0rd
```
8. doublecheck enviroment variables are set properly:
```bash
echo $OPENVPN_ADMIN_USERNAME
echo $OPENVPN_ADMIN_PASSWORD
```
This should return your username and password you will use for the first login into UI. It is mandatory to set this vars on the first application start only. So OpenVPN-UI will create your Admin user with your own credentials.

9. Run `./openvpn-ui` binary and login with your new credentials.

10. Go to `Configuration > OpenVPN Server` and update all the fields with your current `server.conf` options.

11. For security reasons **you have to unset**  vars after successful login, so it will be removed from the local server environment:

```bash
unset OPENVPN_ADMIN_USERNAME
unset OPENVPN_ADMIN_PASSWORD
```

  </details>


### Image tags and security updates

| Tag | Moves to | Use it for |
|---|---|---|
| `0.13` | every 0.13 release and security fix | servers, recommended |
| `0.12`, `0.11`, `0.10`, `0.9` | nothing anymore, they stay on 0.12.1, 0.11.0, 0.10.1 and 0.9.11 | please change to `0.13` |
| `0.13.1` | rebuilds with updated Alpine packages, but only while it is the newest version | staying on one version. It gets no fixes after the next release, and never fixes in Go code, they are released as `0.13.0.1` |
| `0.13.1-` and a date | nothing, it is fixed. Exists from the first rebuild of a version on | going back to an earlier image |
| `latest` | every release and security fix | trying it out |
| `dev` | every change on `main`, amd64 only | testing |

A nightly run scans the released images of `openvpn-ui` and `openvpn-server`. If a fix for a known vulnerability is available, it builds a new image, tests it with real VPN clients and only then moves the tags:

```mermaid
flowchart LR
  A[Scan at night] -->|Alpine package| B[Rebuild the release]
  A -->|Go module, update merged| C[Patch release]
  C -.->|fails, but Alpine has fixes too| B
  B --> D[Tests on the candidate]
  C --> D
  D -->|pass| E[Move the tags]
  D -->|fail| F[Issue, tags stay]
```

Your server does not update itself. Get the new images with `docker compose pull`, then recreate the containers. To go back, set a fixed tag in your Compose file.

For maintainers: the run is [nightly.yml](.github/workflows/nightly.yml). It moves tags only while the repository variable `NIGHTLY_PUBLISH` is `true`, and reports problems in an issue with the label `security-rebuild`, also when the Alpine version of an image gets no more security fixes. If a new version of `openvpn-ui` needs a new `openvpn-server`, release the server first, because the tests use its released image.

### Upgrade to new Version
During the installtion or upgrade process OpenVPN-UI by itself does not do any changes to your OpenVPN server configuration or PKI infrastructure. However it is recommended to perform backup of your `PKI infrastructure`, `server.conf`, `client.conf` and `data.db` before following with upgrade steps.

  <details>
    <summary>Backup</summary>

#### Backup
To backup your PKI infrastructure, server, client configuration files and OpenVPN-UI DB you can use `backup.sh` script which is in [`build/assets` directory](build/assets/backup.sh) (since the release `0.6`), it is also part of [openvpn-aws](https://github.com/d3vilh/openvpn-aws) and [Raspberry-Gateway](https://github.com/d3vilh/raspberry-gateway) projects (right in openvpn-server directory).

Copy the script in your home directory(any directory in fact):
```shell
cp -p build/assets/backup.sh ~/
```

Then run the script:
```shell
sudo ./backup.sh -b ~/openvpn-server backup/openvpn-server-030923-1
```
This copies `config`, `db`, `pki`, `staticclients`, `clients`, `server.conf`, `.env`, `fw-rules.sh`, `checkpsw.sh`, `docker-compose.yml` and, if it exists, `ca` from `~/openvpn-server` to `~/backup/openvpn-server-030923-1`. Copy other scripts of your own yourself.

> **The script of version 0.13.1 and earlier leaves out `server.conf` and `.env`.** Take the current one, and make a new backup.

The backup contains private keys and passwords. Keep it in a safe place, not only on the server.

You can confirm all files are backed up with `sudo ls -A backup/openvpn-server-030923-1`, and go to the "Upgrade" step.

  </details>

  <details>
    <summary>Upgrade</summary>

#### Upgrade
To upgrade OpenVPN-UI to the latest version, you have to save old container image, remove old container and deploy new container with upgraded image.

##### Preparation
1. Check which OpenVPN-UI version image is currently used:
```shell
docker inspect --format='{{json .Config.Labels}}' openvpn-ui
{"maintainer":"Mr.Philipp <d3vilh@github.com>","version":"0.5"}
```
> **Note**: Old container versions (below ver 0.5) does not have "version" tag.

2. Tag current container image with backup tag:
```shell
docker tag $(docker inspect --format='{{.Image}}' openvpn-ui) local/openvpn-ui:backup
```
3. Make sure your docker-compose.yml file is up to date with **desired new version** of image. The tag `0.13` gets every 0.13 release, a tag such as `0.10` stays on 0.10:
```shell
admin@aws3:~/openvpn $ cat docker-compose.yml | grep image
       image: ozon08/openvpn-ui:0.13
admin@aws3:~/openvpn $
```
During the next container start, docker will use image tag from this file to deploy new container.

##### Upgrade Steps
1. Pull new image to your host. Old image will be replaced:
```shell
docker pull ozon08/openvpn-ui:0.13
```
2. Confirm new image is pulled with desired version:
```shell
docker inspect --format='{{json .Config.Labels}}' ozon08/openvpn-ui:0.13
{"maintainer":"Mr.Philipp <d3vilh@github.com>","version":"0.9.4"}
```
3. Stop and remove old container:
```shell
docker rm openvpn-ui --force
```
4. Deploy new container with updated image:
```shell
cd ~/openvpn-server
docker-compose up -d
```
5. Verify both containers are up and running:
```shell
admin@aws3:~/openvpn $ docker logs openvpn-ui
...
2023/09/03 12:38:50.650 [I] [server.go:280]  http server Running on http://:8080
admin@aws3:~/openvpn $

admin@aws3:~/openvpn $ docker logs openvpn
...
Start openvpn process...
admin@aws3:~/openvpn $
```

##### Verification process
Now when new OpenVPN-UI version is deployed, the DB schema were updated to the latest version automatically during the container start.
* All tables were updated with new fields, existed fields in those tables were not touched to be sure you won't loose any data.
* New tables were created with default values.

Now you need to go to `Configuration > OpenVPN Server` in OpenVPN UI webpage and review and update all options fields very carefully.

Here is example of Server configuration page with new fields after the upgrade from version 0.3 to 0.9:

<img src="https://raw.githubusercontent.com/OZON08/openvpn-ui/main/docs/images/OpenVPN-UI-Upgrade.01.png" alt="Openvpn-ui upgrade" width="500" border="1"/>

You have to update empty fields with options from your current `server.conf` and **only then** press **`Save Config`** button.

All fields to review are **marked** with <strong><span style="color:#337ab7" title="New format in this version">!</span></strong> sign:

<img src="https://raw.githubusercontent.com/OZON08/openvpn-ui/main/docs/images/OpenVPN-UI-Upgrade.02.png" alt="Openvpn-ui upgrade" width="500" border="1"/>

Here is how it should looks like:

<img src="https://raw.githubusercontent.com/OZON08/openvpn-ui/main/docs/images/OpenVPN-UI-Upgrade.03.png" alt="Openvpn-ui upgrade" width="500" border="1"/>

> **Important Note!**: In version 0.6 format of some fields has been changed! Please pay attention that before saving config you have to update all the fields with new format, otherwise OpenVPN Server will not start.

New `server.conf` file will be applied immedeately, after you press **`Save Config`** button.

Next, you have to update `OpenVPN UI`, `OpenVPN Client` and `EasyRSA vars` pages the same way.

And you are done with the upgrade process.

  <details>
      <summary>DB Schema changes</summary>

   ##### DB Schema changes 0.3 to 0.9 versions
   You have nothing to do with the DB schema, just for your information.

  | Version | Table             | New Field                     | New OpenVPN UI gui location     |
  |---------|-------------------|-------------------------------|---------------------------------|
  | **0.3** | o_v_config        | o_v_config_log_version        | Configuration > OpenVPN Server  |
  | 0.3     | o_v_config        | o_v_config_status_log         | Configuration > OpenVPN Server  |
  | 0.3     | settings          | server_address                | moved to Configuration > OpenVPN Client |
  | 0.3     | settings          | open_vpn_server_port          | moved to Configuration > OpenVPN Client |
  | **0.4** | o_v_client_config | new table                     | Configuration > OpenVPN Client  |
  | 0.4     | easy_r_s_a_config | new table                     | Configuration > EasyRSA vars    |
  | 0.4     | settings          | easy_r_s_a_path               | Configuration > OpenVPN-UI      |
  | **0.5** | **no schema changes** | **no schema changes**     | **no schema changes**           |
  | **0.6** | o_v_config        | o_v_config_topology           | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_user               | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_group              | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_client_config_dir  | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | crl                           | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | t_l_s_control_channel         | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | t_l_s_min_version             | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | t_l_s_remote_cert             | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_ncp_ciphers        | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_logfile            | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_log_verbose        | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_status_log         | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | o_v_config_status_log_version | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | custom_opt_one                | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | custom_opt_two                | Configuration > OpenVPN Server  |
  | 0.6     | o_v_config        | custom_opt_three              | Configuration > OpenVPN Server  |
  | **0.7** | **no schema changes** | **no schema changes**     | **no schema changes**           |
  | **0.8** | **no schema changes** | **no schema changes**     | **no schema changes**           |
  | **0.9** | **no schema changes** | **no schema changes**     | Donate here https://u24.gov.ua  |
  | **0.9.2** | user            | is_admin                      | Your username > Profile         |
  | **0.9.3** | o_v_config      | func_mode                     | Configuration > OpenVPN Server  |
  | **0.9.3** | o_v_config      | script_security               | Configuration > OpenVPN Server  |
  | **0.9.3** | o_v_config      | user_pass_verify              | Configuration > OpenVPN Server  |    
  | **0.9.3** | o_v_client_config | func_mode                   | Configuration > OpenVPN Client  |
  | **0.9.3** | o_v_client_config | t_f_a_issuer                | Configuration > OpenVPN Client  |
  | **0.9.3** | o_v_client_config | custom_conf_one             | Configuration > OpenVPN Client  |
  | **0.9.3** | o_v_client_config | custom_conf_two             | Configuration > OpenVPN Client  |
  | **0.9.3** | o_v_client_config | custom_conf_three           | Configuration > OpenVPN Client  |
  | **0.9.4** | **no schema changes** | **no schema changes**     | **no schema changes**           |
  | **0.9.5** | **no schema changes** | **no schema changes**     | **no schema changes**           |
  | **0.9.7** | user_certificate      | new table                     | Profile > Certificate Assignments |
  | **0.10.0** | second_factor, recovery_code, login_policy | new tables | Profile > Two-factor authentication |
  | **0.11.0** | ip_range | new table | Configuration > IP ranges |
  | **0.12.0** | ip_range | access | Configuration > IP ranges |

  </details>

  </details>
  <details>
    <summary>Fallback</summary>

#### Fallback
If for some reason you would like to fallback to the previous version, you need to stop container, restore image, then restore all the files from backup you did before and finally run container with previous image.

##### Container and image fallback
1. Stop and remove updated openvpn-ui container:
```shell
docker rm openvpn-ui --force
```
2. Remove updated openvpn-ui image:
```shell
docker image rm ozon08/openvpn-ui:0.13
```
3. Restore old openvpn-ui image:
```shell
docker tag local/openvpn-ui:backup ozon08/openvpn-ui:0.13
```
4. Confirm you have old image version:
```shell
docker inspect --format='{{json .Config.Labels}}' ozon08/openvpn-ui:0.13
{"maintainer":"Mr.Philipp <d3vilh@github.com>","version":"0.5"}
```

##### Restore OpenVPN Server enviroment
1. Run restore script:
```shell
sudo ./backup.sh -r ~/openvpn-server backup/openvpn-server-030923-1
```
This **deletes** the current directories, also certificates and revocations that are newer than the backup, and restores the copied ones to `~/openvpn-server`. It lists certificates that were revoked since then and asks again, because they become valid. Revoke them after the restore. An existing directory `ca` stays as it is, and so does every file that is not in the backup. The script names them.

> **Note v.0.3**: There was bug in version 0.3 where data.db file were not shared over the volume, so you have to restore it manually: `docker cp backup/data.0.3.db openvpn-ui:/opt/openvpn-ui/data.db`

##### Restore container
1. Run docker-compose up to deploy new container with old image:
```shell
cd ~/openvpn-server
docker-compose up -d
```
2. Verify both containers are up and running:
```shell
admin@aws3:~/openvpn $ docker logs openvpn-ui
...
2023/09/03 12:38:50.650 [I] [server.go:280]  http server Running on http://:8080
admin@aws3:~/openvpn $

admin@aws3:~/openvpn $ docker logs openvpn
...
Start openvpn process...
admin@aws3:~/openvpn $
```

Thats it you are back to the previous version. 
  </details>

## Configuration
**OpenVPN UI** can be accessed on own port (*e.g. http://localhost:8080), the default user and password is `admin/gagaZush` preconfigured in `config.yml` if you are using Raspberry-Gateway or Openvpn-aws projects. For standalone installation, you can pass your own credentials via environment variables to container (refer to [Manual installation](https://github.com/OZON08/openvpn-ui#manual-installation)).

### Container volume
The container volume can be initialized by using the [OZON08/openvpn-server](https://github.com/OZON08/openvpn-server) image with included scripts to automatically generate everything you need on the first run:
 - Diffie-Hellman parameters
 - an EasyRSA CA key and certificate
 - a new private key
 - a self-certificate matching the private key for the OpenVPN server
 - a TLS auth key from HMAC security

However you can generate all the above components on OpenVPN UI `Configuration > Maintenance` page.

### EasyRSA vars
You can update all EasyRSA parameters with OpenVPN UI on `Configuration > EasyRSA vars` page. You also can set custom EasyRSA vars for every new Client Certificate during its creation.

If you are running OpenVPN-UI as manuall installation, please be sure `easy-rsa.vars` is set properly and placed in `.config` container volume as `easy-rsa.vars`. 

In this case your custom EasyRSA options will be applied on the first OpenVPN Server start post PKI init step.

Default EasyRSA configuration can be set in `~/openvpn-server/config/easy-rsa.vars` file:

```shell
set_var EASYRSA_DN           "org"
set_var EASYRSA_REQ_COUNTRY  "UA"
set_var EASYRSA_REQ_PROVINCE "KY"
set_var EASYRSA_REQ_CITY     "Kyiv"
set_var EASYRSA_REQ_ORG      "SweetHome"
set_var EASYRSA_REQ_EMAIL    "sweet@home.net"
set_var EASYRSA_REQ_OU       "MyOrganizationalUnit"
set_var EASYRSA_REQ_CN       "server"
set_var EASYRSA_KEY_SIZE     2048
set_var EASYRSA_CA_EXPIRE    3650
set_var EASYRSA_CERT_EXPIRE  825
set_var EASYRSA_CERT_RENEW   30
set_var EASYRSA_CRL_DAYS     180
```
In the process of installation these vars will be copied to container volume `/etc/openvpn/pki/vars` and used during all EasyRSA operations.

`EASYRSA_CRL_DAYS` is how long the certificate revocation list is valid. **After that, OpenVPN refuses every client.** OpenVPN UI renews the list after half of this time and warns administrators on the start page if that fails. The container of OpenVPN UI has to run for that. This command shows the last day:

```shell
docker exec openvpn openssl crl -in /etc/openvpn/pki/crl.pem -noout -nextupdate
```

### Where the CA key lies

Whoever has the key of the certificate authority (CA) can create valid certificates for your VPN at any time. There are three ways to keep it. All three are supported and tested, and you can change between them without new certificates for your clients.

| | 1. In the PKI | 2. In a container of its own | 3. On another machine |
|---|---|---|---|
| **Setup** | none, this is the default | two directories, one more container | a second machine or VM, two containers, one open port |
| **Who signs** | easyrsa in OpenVPN UI, with `pki/private/ca.key` | `openvpn-signer` on the same host, over a Unix socket | `openvpn-signer` in a protected zone, over TLS |
| **Somebody takes over OpenVPN UI** | key is lost | key is safe | key is safe |
| **Somebody becomes root on the VPN host** | key is lost | key is lost | key is safe |
| **Suits** | a network at home, or trying it out | everybody with one host | a VPN host that the internet reaches, and a zone that it does not reach |
| **Settings of OpenVPN UI** | none | `SIGNER_SOCKET` | `SIGNER_ADDRESS`, `SIGNER_PIN` |
| **Read on** | | [Container of its own](#ca-key-in-a-container-of-its-own) | [Another machine](#ca-key-on-another-machine) |

"Key is safe" does not mean that nothing happens: whoever controls OpenVPN UI can ask the signer for certificates, but only within its rules, and only until you stop it.

### CA key in a container of its own

This is way 2. The optional container `openvpn-signer` keeps the key instead of the PKI:

```mermaid
flowchart LR
    B[Browser] -->|HTTPS| UI
    subgraph host[Docker host]
        UI[openvpn-ui<br>web interface, no CA key]
        S[openvpn-signer<br>no network, read-only]
        V[openvpn<br>VPN server]
        CA[(./ca<br>CA key, record)]
        P[(./pki<br>certificates, revocation list)]
        UI -->|"Unix socket ./signer:<br>sign, revoke, list, status"| S
        S --- CA
        UI --- P
        V --- P
    end
```

The signer decides by its own rules, whatever OpenVPN UI asks for:

| Rule | Setting of `openvpn-signer` |
|---|---|
| It only signs certificates for clients, never for servers or other authorities, and never for the name of your server. | |
| A certificate is valid for a limited number of days. | `SIGNER_MAX_DAYS`, 825 by default |
| Only so many certificates in 24 hours. Revoking always works. | `SIGNER_MAX_PER_DAY`, 50 by default |
| A revocation cannot be taken back. | |
| Every certificate, revocation and refused request is in `ca/ledger.jsonl`. | |

**What it protects against:** somebody who takes over OpenVPN UI can no longer steal the key. **What it does not protect against:** as long as they control OpenVPN UI, they can ask for certificates within these limits, and read the keys of clients, which OpenVPN UI still creates. After such an incident, compare `ca/ledger.jsonl` with your list of certificates and revoke what you do not know. Somebody with root access to the host can read everything.

#### Set up the signer

Your authority, all certificates, the `.ovpn` files and `server.conf` stay as they are. The VPN keeps running, only OpenVPN UI restarts. No step deletes the key.

1. Make a [backup](#backup).
2. Create both directories beside `docker-compose.yml`:
   ```shell
   sudo install -d -o 61196 -g 61195 -m 700 ca
   sudo install -d -o 61196 -g 61195 -m 750 signer
   ```
3. In `docker-compose.yml`, add the service `openvpn-signer` and the two lines with `signer` of the service `openvpn-ui` from [`docs/docker-compose.yml`](docs/docker-compose.yml).
4. Take over the authority. The restart lets the signer read the files of `pki`. The import copies the key and all revocations, and changes nothing in `pki`:
   ```shell
   docker compose restart openvpn-ui
   ```
   Wait until OpenVPN UI answers in the browser again, then:
   ```shell
   docker compose run --rm -v ./pki:/import:ro openvpn-signer import /import
   ```
5. Start both containers:
   ```shell
   docker compose up -d openvpn-signer openvpn-ui
   ```
6. The start page of OpenVPN UI now shows "CA key: in the container of the signer", and a warning about the copy in the PKI. Move this copy to a safe place **outside of the server**, for example an encrypted USB stick. Check that you can read it there before you remove it here. Older backups of `pki` contain the key as well.

On the page "Maintenance", the actions that would delete or replace the certificate authority are now switched off:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Signer.png" alt="Maintenance page with a signer, six buttons are switched off" width="1000" border="1" />

**Back up `./ca` from now on.** It holds the key and all revocations. Without it and without your copy of the key, you can neither create nor revoke certificates.

#### Certificate of the server

OpenVPN UI cannot renew it any more, because the signer gives it certificates for clients only. On the host, this command signs the request that already exists. It writes a new file, so check it before you replace `pki/issued/server.crt`:

```shell
sudo cat pki/reqs/server.req | docker exec -i openvpn-signer openvpn-signer sign-server > server-new.crt
```

#### Back to signing without the signer

1. Copy `ca.key` back to `pki/private/ca.key`.
2. Remove `SIGNER_SOCKET` from `docker-compose.yml` and run `docker compose up -d openvpn-ui`.
3. Stop the container with `docker compose stop openvpn-signer`.

Certificates and revocations of the signer stay in force. To use the signer again later, keep the directory `./ca`: OpenVPN UI hands over the revocations of the meantime. New certificates of the meantime work too.

### CA key on another machine

This is way 3, from version 0.14 on. The signer runs on a machine that neither the internet nor VPN clients reach. It has the same rules as [on one host](#ca-key-in-a-container-of-its-own). A second container, `openvpn-gate`, accepts the connection of OpenVPN UI:

```mermaid
flowchart LR
    subgraph vpn[VPN host, reachable from the internet]
        UI[openvpn-ui<br>no CA key]
        V[openvpn<br>VPN server]
        P[(./pki<br>certificates, revocation list)]
        UI --- P
        V --- P
    end
    subgraph zone[Machine in the protected zone]
        G[openvpn-gate<br>port 8443, no CA key]
        S[openvpn-signer<br>no network]
        CA[(./ca<br>CA key, record)]
        G -->|Unix socket| S
        S --- CA
    end
    UI ==>|"TLS 1.3, both sides<br>show their key"| G
```

OpenVPN UI and the gate each create a key of their own and know the fingerprint of the other one, as with SSH. They accept nobody else, not even at the first contact. These keys never run out. Fingerprints are not secret.

**What it does not protect against:** as long as somebody controls OpenVPN UI or the VPN host, they can ask for certificates within the limits of the signer. To end that, run `docker compose stop openvpn-gate` on the other machine. Two virtual machines on the same hypervisor do not protect you from somebody who controls the hypervisor.

#### Set up the machine of the signer

`10.0.50.10` stands for the address of the machine of the signer. Your certificates, `.ovpn` files and `server.conf` stay as they are, and the VPN keeps running. From step 2 to step 6, OpenVPN UI cannot create, renew or revoke certificates.

1. Make a [backup](#backup), and update `openvpn-ui` to version 0.14 or later.
2. **VPN host:** in `docker-compose.yml`, add both settings to the service `openvpn-ui`. If you have used the signer on this host, remove `SIGNER_SOCKET` and the service `openvpn-signer`, and stop it with `docker rm -f openvpn-signer`. **It must never start again**, because two signers with the same key do not know the revocations of each other.
   ```yaml
   - SIGNER_ADDRESS=10.0.50.10:8443
   - SIGNER_PIN=${SIGNER_PIN:-}
   ```
   Run `docker compose up -d openvpn-ui`. The start page now says that `SIGNER_PIN` is missing. At the bottom, it shows the fingerprint of OpenVPN UI, which you need in the next step.
3. **Machine of the signer:** in a new directory, store [`docs/docker-compose.signer.yml`](docs/docker-compose.signer.yml) as `docker-compose.yml`, create the directories, and enter the fingerprint of OpenVPN UI:
   ```shell
   sudo install -d -o 61196 -g 61195 -m 700 ca
   sudo install -d -o 61196 -g 61195 -m 750 signer
   sudo install -d -o 61197 -g 61195 -m 700 gate
   echo "GATE_CLIENT_PIN=sha256:..." > .env
   ```
4. Bring the authority there, over a way that you trust. The archive contains the CA key, so delete it on every machine afterwards.
   - **You have used the signer on the VPN host:** pack its directory, and unpack it on the machine of the signer beside `docker-compose.yml`. Only root can read the archive:
     ```shell
     sudo sh -c 'umask 077; tar --numeric-owner -czf authority.tar.gz ca'   # VPN host
     sudo tar --numeric-owner -xzpf authority.tar.gz                        # machine of the signer
     ```
   - **The key is still in the PKI:** run `docker compose restart openvpn-ui`, wait until it answers, and pack `pki` instead of `ca` with the same commands. After unpacking, import it. Then delete this copy of `pki` on the machine of the signer:
     ```shell
     docker compose run --rm -v ./pki:/import:ro openvpn-signer import /import
     ```
5. Start both containers and show the fingerprint of the gate:
   ```shell
   docker compose up -d
   docker compose exec openvpn-gate openvpn-signer gate fingerprint
   ```
6. **VPN host:** enter this fingerprint as `SIGNER_PIN=sha256:...` in the file `.env`, and run `docker compose up -d openvpn-ui`. The start page now shows "CA key: on another machine" and no error.

   <img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-SignerRemote.png" alt="Start page with the CA key on another machine and the fingerprint of OpenVPN UI" width="1000" border="1" />

7. Move `ca` and `pki/private/ca.key`, whichever is left on the VPN host, to a safe place **outside of both machines**. Check that you can read it there before you remove it here. Older backups contain the key as well.
8. Set the firewall, see below, and back up `ca` and `gate` of the machine of the signer from now on.

#### Firewall

| From | To | |
|---|---|---|
| VPN host | machine of the signer, TCP port 8443 | allow |
| everything else, also VPN clients | machine of the signer | block |
| machine of the signer | VPN host and your other networks | block |
| machine of the signer | internet | only for updates and time |

Set these rules in the firewall between the zones, not only on the machine: Docker opens published ports past tools such as `ufw`.

VPN clients can look like the VPN host to that firewall, because the server hides them behind its own address. So add this line to `fw-rules.sh` of the VPN server, and restart the container `openvpn` once. This interrupts all clients for a moment, and containers with `network_mode: service:openvpn` must be restarted after it:

```shell
iptables -I FORWARD -i tun0 -d 10.0.50.10 -j DROP
```

If the line is missing, the gate still refuses every client, because it does not know their keys.

#### Good to know

- **The other machine is not reachable:** clients still connect. The revocation list is valid for 180 days and renewed after 90, so there is plenty of time. Certificates can only be created, renewed or revoked when the connection is back.
- **Clocks:** let both machines get their time from a time server. The start page warns from a difference of one minute on. Certificates and revocation lists begin one hour earlier, so small differences do no harm. A list that would be invalid on the VPN host is not used.
- **Updates:** update one machine after the other. OpenVPN UI and signer work together if they are not more than one minor version apart.
- **Machine without internet:** load the image on another one, and bring it over with `docker save ozon08/openvpn-ui:0.14 | gzip > image.tar.gz` and `docker load < image.tar.gz`. Such a machine only gets security fixes if you repeat this.
- **Another fingerprint:** if the start page reports one, run the command of step 5 again. If it shows a different one than the start page, somebody else answers.
- **Change a key:** delete `db/signer.key` on the VPN host or `gate/tls.key` on the machine of the signer, restart the container, and enter the new fingerprint on the other side. `SIGNER_PIN` and `GATE_CLIENT_PIN` also take two fingerprints with a comma between them.
- **Certificate of the server:** copy `pki/reqs/server.req` to the machine of the signer, and sign it there. Check the new file before you replace `pki/issued/server.crt` on the VPN host:
  ```shell
  docker exec -i openvpn-signer openvpn-signer sign-server < server.req > server-new.crt
  ```
- **Back to one host:** stop both containers on the machine of the signer, and bring `ca` back with the commands of step 4. Then go on with step 3 of [Set up the signer](#set-up-the-signer), without the import. To return to easyrsa, follow [Back to signing without the signer](#back-to-signing-without-the-signer), and remove `SIGNER_ADDRESS` and `SIGNER_PIN` instead of `SIGNER_SOCKET`.

### Network configuration

This setup use `tun` mode by default, because it works on the widest range of devices. `tap` mode, for instance, does not work on Android, except if the device is rooted.

The default topology is `subnet`, because it works on the widest range of OS. `p2p`, for instance, does not work on Windows.

The server config by default [specifies](https://github.com/OZON08/openvpn-server/tree/main/config/server.conf#L35) `push redirect-gateway def1 bypass-dhcp`, meaning that after establishing the VPN connection, all traffic will go through the VPN. This might cause problems if you use local DNS recursors which are not directly reachable, since you will try to reach them through the VPN and they might not answer to you. If that happens, use public DNS resolvers like those of OpenDNS (`208.67.222.222` and `208.67.220.220`) or Google (`8.8.4.4` and `8.8.8.8`).

If you wish to use your local DNS server (Pi-Hile?), you have to modify a [dns-configuration](https://github.com/OZON08/openvpn-server/tree/main/config/server.conf#L21) with your local DNS IP address. 

This also can be done easy via `"Configuration" > "OpenVPN Server" > "Push DHCP"` options on OpenVPN UI webpage.

### OpenVPN client subnets. Guest and Home users

By default [OZON08/openvpn-server](https://github.com/OZON08/openvpn-server) OpenVPN server uses option `server 10.0.70.0/24` as **"Trusted"** subnet to grab dynamic IPs for all your Clients which, by default will have full access to your **"Private/Home"** subnet, as well as Internet over VPN.
However you can be desired to share internet over VPN with specific, Guest Clients and restrict access to your **"Private/Home"** subnet. For this scenario [OZON08/openvpn-server](https://github.com/OZON08/openvpn-server) `server.conf` configuration file has special `route 10.0.71.0/24` option, aka **"Guest users"** subnet.

<p align="center">
<img src="https://github.com/d3vilh/raspberry-gateway/blob/master/images/OVPN_VLANs.png" alt="OpenVPN Subnets" width="700" border="1" />
</p>

To assign desired subnet policy to the specific client, you have to define static IP address for the client during its profile/Certificate creation.
To do that, choose an address in the field `"Static IP"` when you create the certificate, or later with the button `"Change IP"` on the `"Certificates"` page. See [IP ranges](#ip-ranges).

A client outside the `server` network also needs a gateway in its own network. Without it, the client connects, but its traffic does not use the VPN. OpenVPN UI writes both lines for new certificates and lists existing clients without a gateway on the `"Certificates"` page. A file written by hand looks like this:

```shell
# staticclients/<name>
ifconfig-push 10.0.71.2 255.255.255.0
push "route-gateway 10.0.71.1"
```

> Keep in mind, by default, all the clients have full access, so you don't need to specifically configure static IP for your own devices, your home devices always will land to **"Trusted"** subnet by default. 

### IP ranges

Under `"Configuration > IP ranges"`, administrators divide the networks of the server into named ranges, for example for family, devices and guests. The networks come from `server.conf`: the one in `server`, and each additional one in a `route` line. A range has at most 512 addresses, lies in one network and does not overlap another range.

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Ranges.png" alt="IP ranges in the networks of the server" width="600" border="1" />

The field `"Static IP"` then offers the free addresses of each range. OpenVPN UI refuses an address that another client has or uses at the moment. When a certificate is removed, its address is free again.

To change the address of an existing client, press `"Change IP"` on the `"Certificates"` page. The certificate and the `.ovpn` file stay as they are. The new address applies from the next connection on, or after a few seconds with `"End the current connection now"`.

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Change-IP.png" alt="Change the static IP of a client" width="600" border="1" />

**Dynamic addresses:** by default, the server gives clients without a static IP any address of its network, also one of your ranges. A client cannot connect while another one has its static IP. The page warns about it and shows two lines for `server.conf` that keep the dynamic addresses out of your ranges, such as:

```shell
server 10.0.70.0 255.255.255.0 nopool
ifconfig-pool 10.0.70.100 10.0.70.254 255.255.255.0
```

#### Access rights of a range

With `openvpn-server` 0.7.0 or newer, you choose for each range what its clients reach:

| Access rights | Home network | Internet | Other VPN clients | Services on the VPN server |
|---|---|---|---|---|
| Home network and internet | rights of the network | rights of the network | yes | yes |
| Only home network | yes | no | no | yes |
| Only internet | no | yes | no | only DNS |

The rights of the network come from the server: clients in `TRUST_SUB` have full access, clients in `GUEST_SUB` do not reach the home network. A range can only restrict them further.

* A change applies within a few seconds and disconnects nobody. The page shows it as active after the server has confirmed it.
* The rights belong to the address. Give the clients of a restricted range a static IP, and keep the dynamic addresses out of it.
* All traffic of the clients goes through the VPN by default. Clients with "Only home network" have no internet then while they are connected, and need a DNS server in the home network or on the VPN server. Without the VPN connection the rights do not apply.
* The home network can still open connections to all clients, for example to a camera.
* The rights only cover IPv4, and not the networks behind a client (`iroute`). The page warns about both. A proxy in the home network or on the server can still lead a client to the internet.
* `HOME_SUB` in the container of the server says what the home network is.
* OpenVPN UI keeps the ranges and their rights in its database. If it starts with a new, empty database, the restrictions are gone, so back up `data.db`.

OpenVPN UI only hands over the addresses and rights in `config/access.conf`. The server checks them and builds the firewall rules itself, see [its README](https://github.com/OZON08/openvpn-server#access-rights-per-ip-range). A file that you wrote there by hand is not changed.

With an older server, no restriction can be chosen. Set `TRUST_SUB` and `GUEST_SUB` in the container of OpenVPN UI too, and the page at least names the rights of each network.

### Firewall rules

By default `docker_entrypoint.sh` of [OZON08/openvpn-server](https://github.com/OZON08/openvpn-server) OpenVPN Server container will apply following Firewall rules:

```shell
IPT MASQ Chains:
MASQUERADE  all  --  ip-10-0-70-0.ec2.internal/24  anywhere
MASQUERADE  all  --  ip-10-0-71-0.ec2.internal/24  anywhere
IPT FWD Chains:
       0        0 DROP       1    --  *      *       10.0.71.0/24         0.0.0.0/0            icmptype 8
       0        0 DROP       1    --  *      *       10.0.71.0/24         0.0.0.0/0            icmptype 0
       0        0 DROP       0    --  *      *       10.0.71.0/24         192.168.88.0/24
``` 

You can apply optional Firewall rules in `~/openvpn-server/fw-rules.sh` file, which will be executed on the container start. 

Here is example of blocking all the traffic between 2 "Trusted" subnet clients:
```shell
~/openvpn-server $ cat fw-rules.sh
iptables -A FORWARD -s 10.0.70.88 -d 10.0.70.77 -j DROP
iptables -A FORWARD -d 10.0.70.77 -s 10.0.70.88 -j DROP
```

Check detailed subnets description on [here](https://github.com/OZON08/openvpn-ui/tree/main#openvpn-client-subnets-guest-and-home-users).

### OpenVPN Pstree structure

All the Server and Client configuration located in Docker volume and can be easely tuned. Here are tree of volume content:

```shell
|-- server.conf   //OpenVPN server configuration file
|-- clients
|   |-- your_client1.ovpn
|-- ca                //Only with the signer on this host: CA key, revocations and record
|-- config
|   |-- access.conf   //Access rights of the IP ranges
|   |-- client.conf
|   |-- easy-rsa.vars //EasyRSA vars draft, see below real vars file.
|-- db
|   |-- 2fa.key       //Encrypts the second factors in data.db
|   |-- data.db       //OpenVPN UI DB
|   |-- signer.key    //Only with the signer on another machine: key of OpenVPN UI for the connection
|-- log
|   |-- openvpn.log
|-- pki
|   |-- ca.crt
|   |-- vars          // EasyRSA real vars, used by all applications
|   |-- certs_by_serial
|   |   |-- your_client1_serial.pem
|   |-- crl.pem
|   |-- dh.pem
|   |-- index.txt
|   |-- issued
|   |   |-- server.crt
|   |   |-- your_client1.crt
|   |-- openssl-easyrsa.cnf
|   |-- private
|   |   |-- ca.key    //Not with a signer, see "Where the CA key lies"
|   |   |-- your_client1.key
|   |   |-- server.key
|   |-- renewed
|   |   |-- certs_by_serial
|   |   |-- private_by_serial
|   |   |-- reqs_by_serial
|   |-- reqs
|   |   |-- server.req
|   |   |-- your_client1.req
|   |-- revoked
|   |   |-- certs_by_serial
|   |   |-- private_by_serial
|   |   |-- reqs_by_serial
|   |-- safessl-easyrsa.cnf
|   |-- serial
|   |-- ta.key
|-- run               //Created by the server: management socket, version, active access rights
|-- signer            //Only with the signer on this host: its socket
|-- staticclients     //Static IP addresses of the clients
```

### Generating .OVPN client profiles
  <details>
      <summary>How to generate .OVPN client profile</summary>
You can update external client IP and port address anytime under `"Configuration > OpenVPN Client"` menue. 

For this go to `"Configuration > OpenVPN Client"`:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ext_serv_ip1.png" alt="Configuration > Settings" width="350" border="1" />

And then update `"Connection Address"` and `"Connection Port"` fields with your external Internet IP and Port. 

To generate new Client Certificate go to `"Certificates"`, then press `"Create Certificate"` button, enter new VPN client name, complete all the rest fields and press `"Create"` to generate new Client certificate:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ext_serv_ip2.png" alt="Server Address" width="350" border="1" />  <img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-New_Client.png" alt="Create Certificate" width="350" border="1" />

To download .OVPN client configuration file, press on the `Client Name` you just created:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-New_Client_download.png" alt="download OVPN" width="350" border="1" />

Install [Official OpenVPN client](https://openvpn.net/vpn-client/) to your client device.

Deliver .OVPN profile to the client device and import it as a FILE, then connect with new profile to enjoy your free VPN:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Palm_import.png" alt="PalmTX Import" width="350" border="1" /> <img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Palm_connected.png" alt="PalmTX Connected" width="350" border="1" />

  </details>

### Renew Certificates for client profiles
  <details>
      <summary>How to renew old client profile</summary>
To renew certificate, go to `"Certificates"` and press `"Renew"` button for the client you would like to renew certificate for:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Cert-Renew.01.png" alt="Renew OpenVPN Certificate" width="600" border="1" />

Right after this step new Certificate will be genrated and it will appear as new client profile with the same Client name. At this point both client profiles will have updated Certificate when you try to download it.

Once you will deliver new client profile with renewed Certificate to you client, press `"Revoke"` button for old profile to revoke old Certificate, old client profile will be deleted from the list.

If, for some reason you still would like to keep old certificate you have to `"Revoke"` new profile, old certificate will be rolled back and new profile will be deleted from the list.

Renewal process will not affect active VPN connections, old client will be disconnected only after you revoke old certificate or certificate term of use will expire.
  </details>

### Revoking .OVPN profiles
  <details>
      <summary>How to revoke client certificate</summary>

If you would like to prevent client to use yor VPN connection, you have to revoke client certificate. From then on, the server refuses every new connection with it, without a restart.
You can do it via OpenVPN UI `"Certificates"` menue, by pressing `"Revoke"`` amber button:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Revoke.png" alt="Revoke Certificate" width="600" border="1" />

An open connection is not closed at once. To end it immediately, restart the service, which interrupts all clients for a moment. It can be done from the same `"Certificates"` page, by pressing Restart red button:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Restart.png" alt="OpenVPN Restart" width="600" border="1" />

You can do the same from the `"Maintenance"` page.

To delete the certificate from the server, you have to press `"Delete"` button.
  </details>

### Two Factor Authentication (2FA)
Starting from vestion `0.9.3` OpenVPN-UI has Two Factor Authentication (2FA) feature.
OpenVPN-UI uses [oath-toolkit](https://savannah.nongnu.org/projects/oath-toolkit/) for two factor authentication. Means you don't need any ThirdParty 2FA provider.
When generating 2FA-enabled certificates OpenVPN-UI will provide QR code with 2FA secret, which you can scan with your 2FA app (Google Authenticator [iOS](https://apps.apple.com/us/app/google-authenticator/id388497605), [Android](https://play.google.com/store/apps/details?id=com.google.android.apps.authenticator2&pcampaignid=web_share), Microsoft Authenticator [iOS](https://apps.apple.com/us/app/microsoft-authenticator/id983156458), [Android](https://play.google.com/store/apps/details?id=com.azure.authenticator&pcampaignid=web_share), etc) to get 2FA token for connection with this certificate.

2FA Certificates **`Renewal`**, **`Revoke`** and **`Delete`** process is the same as for regular certificates.

#### To enable 2FA you have to:

* Go to `"Configuration > OpenVPN Client"` page and enable `"Two Factor Authentication"` option to switch Certificates interface to 2FA mode, so you can generate certificates with 2FA enabled and access 2FA QR code for already generated certificates.

  > **Note**: You can generate 2FA-ready certificates at this stage, then deliver 2FA Certificates to all your client devices and enable 2FA Server support later, when you'll be ready to use it. Before that Server will still accept non 2FA-ready certificates only.

* Go to `"Configuration > OpenVPN Server"` page and enable `"Two Factor Authentication"` option for OpenVPN Server backend. Once 2FA is enabled for Server, OpenVPN-Server **will allow 2FA connections only** (non 2FA-ready certificates won't connect).

#### 2FA .OVPN profiles creation
  <details>
      <summary>How to generate 2FA Certificate</summary>

Procedure for 2FA generation is the same as for regular certificate, but you have to use the uniq `2FA Name` in the email-kind format:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-Cert-Create.png" alt="2FA Certificate create" width="600" border="1" />

> **Note**: For Multifactor Authentication (MFA), you can add one more password by completing **`Passphrase`** option. 

Both **`Passphrase`** and **`Static IP`** are optional parameters.

When you complete all the fields, click on **`Create`** and your new 2FA Certificate will be ready.

Once this done, you can click on the new certificate in the `Certificates` page to see all the details including QR code for 2FA token:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-Cert-details.png" alt="2FA Certificate details" width="600" border="1" />

You can copy or email this information directly to happy 2FA certificate owner.
  </details>

#### 2FA certificates usage
  <details>
      <summary>How to add 2FA profile to client</summary>

To use 2FA certificate you have to install 2FA app on your device (**Google Authenticator** [iOS](https://apps.apple.com/us/app/google-authenticator/id388497605), [Android](https://play.google.com/store/apps/details?id=com.google.android.apps.authenticator2&pcampaignid=web_share), **Microsoft Authenticator** [iOS](https://apps.apple.com/us/app/microsoft-authenticator/id983156458), [Android](https://play.google.com/store/apps/details?id=com.azure.authenticator&pcampaignid=web_share), etc) and scan QR code from the `Certificates` details page.

After scanning QR-code, new Authenticator profile will be created in your 2FA app with the same name as your 2FA Certificate name:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-mobi-authenticator.png" alt="2FA Authenticator" width="350" border="1" />

Then you have to download and deliver `.OVPN profile` to [OpenVPN Connect app](https://openvpn.net/client/) and open it as a file. Following window appear:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-mobi-profile-add.png" alt="2FA OpenVPN Connect profile add" width="350" border="1" />

Click `Add` to add new profile to OpenVPN Connect. Then you will be asked to enter your Username. As username use `2FA Name` which you used during Certificate/profile generation (as precisely as you can. `2FA Name` is part of authentication process):

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-mobi-username.png" alt="2FA OpenVPN Connect profile username" width="350" border="1" />

When you'll be prompted to Enter the password, you have to enter your 2FA token from your 2FA app:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-mobi-password.png" alt="2FA OpenVPN Connect profile 2FA password" width="350" border="1" />

Connection will be suceeded if you entered `2FA Name` and 2FA token correctly.

For MFA authentication you can use optional `Passphrase` when generating new Client certificate, to protect your 2FA token with additional password. In this case you have to enter your `Passphrase` as a `Private Key Password` and 2FA token as `Password`: 

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-2FA-mobi-password-cert.png" alt="2FA OpenVPN Connect profile 2FA and Certificate passwords" width="350" border="1" />

  </details>

### Limit for failed logins

After 5 wrong passwords for a login, OpenVPN UI refuses this login for 15 minutes, also with the correct password. The lock only applies to the address the attempts came from, so nobody can lock you out from elsewhere. Users who are logged in stay logged in. An address with 20 failures, for any logins, is locked for all logins. With IPv6, a /64 network counts as one address.

The audit log shows a lock as `login.locked`. To remove all locks, restart the container `openvpn-ui`. The login with Google has no limit here, because Google checks the password.

| `app.conf` key | Environment variable | Default | Purpose |
| --- | --- | --- | --- |
| `LoginMaxFailures` | `OPENVPN_UI_LOGIN_MAX_FAILURES` | `5` | Failures of a login before the lock. The limit of an address is four times as high. `0` switches both off |
| `LoginLockMinutes` | `OPENVPN_UI_LOGIN_LOCK_MINUTES` | `15` | Duration of the lock |
| `TrustedProxies` | `OPENVPN_UI_TRUSTED_PROXIES` | *(empty)* | Addresses or networks of your reverse proxies, separated by commas, such as `172.18.0.5` or `172.18.0.0/16` |

**Behind a reverse proxy** such as nginx, Traefik or Caddy, all attempts come from the address of the proxy. Then somebody else can lock your login. Set `OPENVPN_UI_TRUSTED_PROXIES` to the address of the proxy, and OpenVPN UI uses the address in the header `X-Forwarded-For`, also for the audit log. Only list proxies you run: everyone in this list can choose the address that is used.

### Two-factor authentication for the login

This protects the login to OpenVPN UI. The [2FA of VPN connections](#two-factor-authentication-2fa) is separate, with its own codes.

Each user can switch it on under `Profile > Two-factor authentication` and chooses one method:

- **Authenticator app**, such as Aegis, 2FAS or Google Authenticator. Scan the QR code and enter the code the app shows.
- **Email**. This needs a mail server, see below. The app is safer, because it does not depend on the mailbox.

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-TwoFactor.png" alt="Setup of two-factor authentication with the QR code for the app" width="600" border="1" />

You then get 10 recovery codes. Each one logs you in once without the app or the email. Save them outside your phone, they are shown only once.

From then on, the login asks for a code after the password, also after the login with Google. After 5 wrong codes, the user has to wait 15 minutes, from any address. `OPENVPN_UI_LOGIN_MAX_FAILURES` and `OPENVPN_UI_LOGIN_LOCK_MINUTES` change these values, but `0` does not switch this limit off.

Administrators find two functions under `Profile > Managing Profiles`:

- **Require it for all users**: users without it can only open its setup until they are done, also if they are already logged in. Set it up for your own account first.
- **Reset**: for a user who lost the phone and the recovery codes. The password alone is enough to log in then.

If the only administrator is locked out, reset the login on the server, here for `admin`:

```shell
docker exec -u openvpn-ui -w /opt/openvpn-ui openvpn-ui ./openvpn-ui -reset-2fa admin
```

The audit log shows all these actions as `2fa.*`.

**Backup:** the keys of the apps are encrypted in `data.db`. The key for them is in the file `2fa.key` in the same directory. You need both to restore. If you store them in different places, a stolen copy of the database does not reveal the keys. If `2fa.key` is lost, users log in with a recovery code and set up the app again.

**Mail server for codes by email:**

| `app.conf` key | Environment variable | Default | Purpose |
| --- | --- | --- | --- |
| `SmtpHost` | `OPENVPN_UI_SMTP_HOST` | *(empty)* | Name of the mail server. Without it, only the app is offered |
| `SmtpTLS` | `OPENVPN_UI_SMTP_TLS` | `starttls` | `starttls`, `tls` or `none`. `none` only works without a user, for a mail server in your own network |
| `SmtpPort` | `OPENVPN_UI_SMTP_PORT` | 587, 465 or 25 | The default depends on `SmtpTLS` |
| `SmtpUser` | `OPENVPN_UI_SMTP_USER` | *(empty)* | The mail server must support `AUTH PLAIN` |
| `SmtpPassword` | `OPENVPN_UI_SMTP_PASSWORD` | *(empty)* | Password of this user |
| `SmtpFrom` | `OPENVPN_UI_SMTP_FROM` | *(empty)* | Address of the sender, required |

### Login with OpenID Connect

> From version 0.14 on.

Users can log in to OpenVPN UI with an account they already have, at any provider that supports OpenID Connect. It is tested with [Dex](https://dexidp.io/) 2.47 and [Authelia](https://www.authelia.com/) 4.39. This is only about the login to OpenVPN UI. VPN clients still connect with their certificate.

**OpenVPN UI stores no password for these accounts.** An account logs in either with a password or with OpenID, never with both. A change to OpenID deletes the stored password. The password at the provider never reaches OpenVPN UI, and its tokens are not stored.

```mermaid
sequenceDiagram
  participant B as Browser
  participant U as OpenVPN UI
  participant P as Provider
  B->>U: Sign in
  U->>B: go to the provider
  B->>P: log in there
  P->>B: back with a code that works once
  B->>U: code
  U->>P: code and client secret
  P->>U: signed proof of who logged in
  U->>B: second factor if set up, then logged in
```

**1. Register OpenVPN UI at the provider** as a confidential client (with a secret) with the redirect address `https://<address of OpenVPN UI>/login/openid/callback`. For Authelia, for example:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: openvpn-ui
        client_name: OpenVPN UI
        client_secret: '<hash of the secret>'
        redirect_uris: ['https://vpn.example.org/login/openid/callback']
        scopes: [openid, email, profile, groups]
        authorization_policy: two_factor
```

**2. Add the settings** to the `openvpn-ui` container. Keep the secret in the file `.env`, not in the Compose file:

```yaml
      - OPENVPN_UI_OIDC_ISSUER=https://auth.example.org
      - OPENVPN_UI_OIDC_CLIENT_ID=openvpn-ui
      - OPENVPN_UI_OIDC_CLIENT_SECRET=${OPENVPN_UI_OIDC_CLIENT_SECRET}
      - OPENVPN_UI_OIDC_REDIRECT_URL=https://vpn.example.org/login/openid/callback
      - OPENVPN_UI_OIDC_NAME=Authelia
```

| `app.conf` key | Environment variable | Default | Purpose |
| --- | --- | --- | --- |
| `OpenIDIssuer` | `OPENVPN_UI_OIDC_ISSUER` | *(empty)* | Address of the provider, exactly as the provider names it. Must begin with `https://`. Without it, OpenID is off |
| `OpenIDClientID` | `OPENVPN_UI_OIDC_CLIENT_ID` | *(empty)* | Name of OpenVPN UI at the provider |
| `OpenIDClientSecret` | `OPENVPN_UI_OIDC_CLIENT_SECRET` | *(empty)* | Secret of OpenVPN UI at the provider |
| `OpenIDRedirectURL` | `OPENVPN_UI_OIDC_REDIRECT_URL` | *(empty)* | The redirect address from step 1 |
| `OpenIDName` | `OPENVPN_UI_OIDC_NAME` | `OpenID` | Name on the button |
| `OpenIDScopes` | `OPENVPN_UI_OIDC_SCOPES` | `openid email profile` | What OpenVPN UI asks for. For groups, most providers need `groups` too |
| `OpenIDCreateUsers` | `OPENVPN_UI_OIDC_CREATE_USERS` | `false` | `true`: everybody who can log in at the provider gets an account, without administrator rights |
| `OpenIDAdminGroup` | `OPENVPN_UI_OIDC_ADMIN_GROUP` | *(empty)* | Members of this group are administrators, checked at every login. Without it, OpenVPN UI decides. The provider has to send the claim `groups` |

**3. Choose who uses it** under `Profile > Creating new Profiles`, or `Profile > Managing Profiles > Change login` for an existing account:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-OpenID.png" alt="New account that logs in with OpenID" width="600" border="1" />

The first login connects the account if the provider confirms the same email address (`email_verified`). From then on, only the fixed ID of the user at the provider counts. So check the address first: whoever owns it at the provider gets the account.

Good to know:

- **The first administrator always keeps a password.** This is the way in if the provider does not answer.
- Two-factor authentication of OpenVPN UI also applies to OpenID, for whoever set it up or if it is required for all users.
- If you block a user at the provider, a session that is open in OpenVPN UI stays until it ends. Delete the user in OpenVPN UI too.
- After a change to another provider, or if a user got a new account there, use `Change login` again. It removes the old connection.
- If a login is refused, the log of the container names the reason: `docker logs openvpn-ui 2>&1 | grep "Login with OpenID"`.
- The audit log shows `openid.connect`, `user.login_method` and `user.admin`.

### Authentication with Google APIs (OAuth 2.0)
Starting from vestion `0.9.5.5` OpenVPN-UI support [OAuth 2.0 authentication with Google APIs](https://developers.google.com/identity/protocols/oauth2).

Gogle configurations can be passed as Environment Variables. Here we can update secrets , cliendID from [google developer console](https://console.developers.google.com/) and allowed domains checked which email domains are allowed. 

Required ENV variables for google login to work.
>          GOOGLE_CLIENT_ID
>          GOOGLE_CLIENT_SECRET
>          GOOGLE_REDIRECT_URL
>          ALLOWED_DOMAINS

Kudos to [opsnin](https://github.com/OZON08/openvpn-ui/pull/89) for this feature.

### Long-term user monitoring (traffic, IPs, sessions)

Starting from version `0.9.7` OpenVPN-UI ships a long-term monitoring
subsystem that tracks per-user transfer volume, real/virtual IP addresses
and connect/disconnect sessions. Data is persisted locally in SQLite with
a retention policy and can optionally be pushed to an external
**InfluxDB v3** instance for Grafana dashboards or other analytics tools.

> [!NOTE]
> The InfluxDB v3 writer has been verified against **InfluxDB 3 Core** (`influxdb:3.12.2-core`).
> SQLite remains the source of truth; InfluxDB is a best-effort export channel for Grafana.

#### What is collected

- A background scraper reads `openvpn-status.log` every 60s and writes
  each connected client's cumulative byte counters as a `TrafficSample`.
- Connect/disconnect cycles are tracked as `VpnSession` rows (common name,
  real IP, virtual IP, start/end, duration, bytes).
- Samples older than the sample-retention window are aggregated into
  `TrafficHourly` deltas; hourly rows older than the hourly-retention
  window are aggregated into `TrafficDaily` deltas. Daily rows are kept
  indefinitely (they stay small).

The history is visible on the new **Monitor** page in the sidebar and
is also available as JSON under `/api/v1/monitor/sessions` and
`/api/v1/monitor/traffic?cn=<common_name>&range=7d|30d|90d|365d`.

The Monitor page has four tabs:

- **Sessions** — currently-connected clients plus the most recent 50
  sessions (open and closed), with byte counters and a per-user history
  drawer.
- **Users** — one row per common name aggregating session count,
  cumulative bytes and last-seen. Clicking *History* opens the traffic
  JSON for the selected range (7 d / 30 d / 90 d / 365 d).
- **Retention** — live row counts for `traffic_sample`, `traffic_hourly`
  and `traffic_daily` alongside the configured retention windows.
- **InfluxDB** — live writer stats (buffered points, 24 h flushed /
  errors) and an admin form for the InfluxDB URL / database / token.

#### Editing InfluxDB settings from the UI

The InfluxDB tab on the Monitor page lets an administrator save the
URL, database and token into SQLite. These DB values take precedence
over the matching `app.conf` / `OPENVPN_UI_INFLUX_*` environment
variables and the live writer is **hot-reconfigured without a
container restart**. Leaving the token field blank keeps the existing
secret untouched; clearing the URL turns the export off until it is
set again.

A token saved here also wins over a changed `OPENVPN_UI_INFLUX_TOKEN`. If
writes fail with `the request was not authenticated` after a token change,
enter the new token in this form. The form cannot remove a saved token.

#### Configuration

All monitor settings live in `app.conf` and can be overridden via Docker
environment variables. The defaults are safe — SQLite monitoring is on,
InfluxDB export is off.

| `app.conf` key | Environment variable | Default | Purpose |
| --- | --- | --- | --- |
| `MonitoringEnabled` | `OPENVPN_UI_MONITORING_ENABLED` | `true` | Master switch for the scraper + retention GC |
| `MonitoringScrapeIntervalS` | `OPENVPN_UI_MONITORING_SCRAPE_INTERVAL_S` | `60` | How often `openvpn-status.log` is parsed (seconds) |
| `MonitoringSampleRetentionDays` | `OPENVPN_UI_MONITORING_SAMPLE_RETENTION_DAYS` | `30` | After this many days, 1-min samples are rolled up to hourly and pruned |
| `MonitoringHourlyRetentionDays` | `OPENVPN_UI_MONITORING_HOURLY_RETENTION_DAYS` | `365` | After this many days, hourly rows are rolled up to daily and pruned |
| `MonitoringHookToken` | `OPENVPN_UI_MONITORING_HOOK_TOKEN` | *(empty)* | Shared secret for the OpenVPN `client-disconnect` webhook (see below). Must be set to a strong random string to enable the hook. |
| `MonitoringStatusLogPath` | `OPENVPN_UI_MONITORING_STATUS_LOG_PATH` | `<OpenVpnPath>/log/openvpn-status.log` | Override status log location if it is not under the default OpenVPN path |
| `InfluxEnabled` | `OPENVPN_UI_INFLUX_ENABLED` | `false` | Toggle the optional InfluxDB v3 backend |
| `InfluxURL` | `OPENVPN_UI_INFLUX_URL` | `http://influxdb:8181` | InfluxDB v3 HTTP endpoint |
| `InfluxToken` | `OPENVPN_UI_INFLUX_TOKEN` | *(empty)* | InfluxDB v3 API token |
| `InfluxDatabase` | `OPENVPN_UI_INFLUX_DATABASE` | `openvpn` | InfluxDB v3 database / bucket name |
| `InfluxBufferSize` | `OPENVPN_UI_INFLUX_BUFFER_SIZE` | `1000` | In-memory point buffer. Overflow drops oldest. |
| `InfluxFlushIntervalS` | `OPENVPN_UI_INFLUX_FLUSH_INTERVAL_S` | `10` | Flush interval for the point buffer (seconds) |
| `GrafanaURL` | `OPENVPN_UI_GRAFANA_URL` | *(empty)* | Internal URL of a Grafana instance to proxy and embed in the sidebar. Leave empty to hide Grafana from the UI. |

Example docker-compose snippet adding the monitor env vars:

```yaml
    openvpn-ui:
      image: ozon08/openvpn-ui:0.13
      environment:
        - OPENVPN_ADMIN_USERNAME=admin
        - OPENVPN_ADMIN_PASSWORD=changeme
        # Monitor (all optional — defaults are shown)
        - OPENVPN_UI_MONITORING_ENABLED=true
        - OPENVPN_UI_MONITORING_SCRAPE_INTERVAL_S=60
        - OPENVPN_UI_MONITORING_SAMPLE_RETENTION_DAYS=30
        - OPENVPN_UI_MONITORING_HOURLY_RETENTION_DAYS=365
        - OPENVPN_UI_MONITORING_HOOK_TOKEN=change-me-to-a-long-random-string
        # InfluxDB v3 export (optional)
        - OPENVPN_UI_INFLUX_ENABLED=true
        - OPENVPN_UI_INFLUX_URL=http://influxdb:8181
        - OPENVPN_UI_INFLUX_TOKEN=your-influx-api-token
        - OPENVPN_UI_INFLUX_DATABASE=openvpn
```

When `InfluxEnabled=true`, the UI writes two measurements:

- `openvpn_traffic` — tags: `common_name`, `virtual_ip`, `real_ip`; fields:
  `bytes_in`, `bytes_out` (cumulative counters per session).
- `openvpn_session` — tags: `common_name`, `status=closed`; fields:
  `bytes_in`, `bytes_out`, `duration_s`, `real_ip`, `virtual_ip`.

#### OpenVPN `client-disconnect` webhook (optional, recommended)

Saving the form on the OpenVPN Server page keeps lines added to `server.conf` by hand, at the end of the file, unless a form field sets the same directive. Then the form wins. `push`, `route`, `iroute` and `setenv` can repeat, so these are kept next to the form's line. Remove a kept line in the config editor on that page.

The scraper alone closes stale sessions with ~60s lag. For authoritative,
real-time session-end data (exact final byte counts and duration), wire
the bundled `client-disconnect.sh` hook into your OpenVPN server:

1. Copy `/opt/scripts/client-disconnect.sh` from the container (or use
   `build/assets/client-disconnect.sh` from this repo) into your OpenVPN
   server's `scripts/` directory and ensure it is executable.
2. In `server.conf` add:

   ```conf
   script-security 2
   client-disconnect /etc/openvpn/scripts/client-disconnect.sh
   ```

3. Pass these env vars to the OpenVPN server container:

   ```shell
   OPENVPN_UI_URL=http://openvpn-ui:8080
   OPENVPN_UI_HOOK_TOKEN=<same value as OPENVPN_UI_MONITORING_HOOK_TOKEN>
   ```

The hook posts the authoritative session summary to
`/api/v1/monitor/disconnect` using the shared `X-Monitor-Token` header;
requests without a matching token are rejected.

#### Grafana integration (optional)

openvpn-ui can reverse-proxy an internal Grafana instance and embed it
directly in the sidebar. Authentication is handled by openvpn-ui —
Grafana never needs to be exposed to the internet.

The repository ships a ready-made provisioning directory under
`grafana/provisioning/` that auto-loads the InfluxDB datasource and
three dashboards at container start:

| Dashboard | UID | Description |
| --- | --- | --- |
| OpenVPN — Aktive Verbindungen | `openvpn-live` | Live connections, today's traffic & sessions, 1 min refresh |
| OpenVPN — Traffic-Verlauf | `openvpn-traffic` | 30-day history, top users, full monthly bar chart |
| OpenVPN — Nutzer-Detail | `openvpn-user` | Per-CN drill-down with LAG-based throughput chart |

**Docker Compose setup**

Add a Grafana service and InfluxDB 3 Core to your compose stack:

```yaml
networks:
  default:
    ipam:
      config:
        - subnet: 172.30.0.0/24

openvpn-ui:
  networks:
    default:
      ipv4_address: 172.30.0.10   # the only address Grafana trusts, see below
  environment:
    - OPENVPN_UI_GRAFANA_URL=http://grafana:3000   # internal Docker address
    - OPENVPN_UI_INFLUX_URL=http://influxdb:8181
    - OPENVPN_UI_INFLUX_TOKEN=${INFLUX_TOKEN}
    - OPENVPN_UI_INFLUX_DATABASE=openvpn

influxdb:
  image: influxdb:3.12.2-core   # fixed version, update it deliberately
  command: serve --node-id influxdb --query-file-limit 1000
  volumes:
    - influxdb-data:/home/influxdb3/.influxdb3 # INFLUXDB3_DATA_DIR of the image

grafana:
  image: grafana/grafana:latest
  environment:
    - GF_SECURITY_ADMIN_PASSWORD=changeme
    - GF_AUTH_PROXY_ENABLED=true
    - GF_AUTH_PROXY_HEADER_NAME=X-WEBAUTH-USER
    - GF_AUTH_PROXY_AUTO_SIGN_UP=true
    - GF_AUTH_PROXY_WHITELIST=172.30.0.10      # only the UI may set the header
    - GF_USERS_AUTO_ASSIGN_ORG_ROLE=Admin
    - GF_SECURITY_ALLOW_EMBEDDING=true
    - GF_SERVER_ROOT_URL=%(protocol)s://%(domain)s/grafana
    - GF_SERVER_SERVE_FROM_SUB_PATH=true
    - INFLUX_TOKEN=${INFLUX_TOKEN}             # passed through for datasource provisioning
  volumes:
    - grafana-data:/var/lib/grafana
    - ./grafana/provisioning:/etc/grafana/provisioning:ro
```

Installs that mounted `/home/influxdb3/.influxdb` have their data in the container, not in the volume, because the image writes to `.influxdb3`. Copy it out before you recreate the container, otherwise the catalog and the token are gone.

Do not publish the Grafana port. Grafana trusts the login header only from the address in `GF_AUTH_PROXY_WHITELIST`, so a wider range would let other containers and VPN clients sign in as any user.

The `INFLUX_TOKEN` environment variable must be set in your shell or a
`.env` file. The provisioning directory configures the datasource
automatically — no manual setup in the Grafana UI is required.

> **InfluxDB 3 Core note:** The Grafana InfluxDB SQL plugin connects via
> insecure gRPC (h2c) on port 8181. The `--query-file-limit 1000` flag
> is recommended because `openvpn_traffic` accumulates many small Parquet
> files over time. Without it, queries over long time ranges will fail
> once the default limit (250) is exceeded. InfluxDB 3 Enterprise
> compacts files automatically and does not require this workaround.

Once running, a **Grafana** entry appears in the openvpn-ui sidebar.

The two measurements available for dashboards are `openvpn_traffic`
(per-scrape byte counters per client) and `openvpn_session` (closed
sessions with final byte counts and duration).

#### Troubleshooting: InfluxDB rejects the token

**Symptoms:** `InfluxDB write failed: the request was not authenticated` in the UI log, 401 Unauthenticated in Grafana, empty dashboards.

Check in this order. **Do not delete the data directory to get a new token, as that loses all history.**

1. **Mount path.** Run `docker logs <influxdb container> | grep "Object Store"`. The `db_dir` it shows must equal the mount target of the volume. `catalog not found, initializing a new one` on an existing install means the mount misses it. Correct the target and recreate the container, and the old catalog and token come back.
2. **Token saved in the UI.** A token saved in the UI wins over `OPENVPN_UI_INFLUX_TOKEN`. Enter the current token in the InfluxDB form on the Monitor page.
3. **Token really lost.** Follow the [InfluxDB documentation on regenerating the admin token](https://docs.influxdata.com/influxdb3/core/admin/tokens/admin/regenerate/). This step is not tested with this project, because the test machine cannot run `influxdb3`.
   1. Temporarily add `--admin-token-recovery-http-bind` to `influxdb3 serve`. This endpoint needs no authentication, so never publish its port (default `127.0.0.1:8182`).
   2. Inside the container, run `influxdb3 create token --admin --regenerate --host http://127.0.0.1:8182`. The recovery server shuts down after success, and the former token stops working.
   3. Remove the option again. Update the token in `.env` and in the form on the Monitor page, then recreate the Grafana container.

### Per-user Certificate Scoping

Starting from `v0.9.7` administrators can restrict which certificates each user may access.
Without an explicit assignment every non-admin user sees an empty Certificates page and
an empty log — no client data leaks between accounts.

#### How it works

| Role | Certificates | Logs |
|------|-------------|------|
| Admin | All certificates | Full log |
| Regular user | Assigned certificates only | Lines matching assigned CN(s) only |

Certificate access is controlled by a `user_certificate` mapping table in the SQLite DB.
The PKI index (`pki/index.txt`) is still the authoritative source of truth for certificate
validity; the mapping only controls visibility and download access in the UI.

#### Assigning certificates (admin)

1. Open **Username → Profile** and switch to the **Certificate Assignments** tab.
2. **Assign Certificate**: pick a user and a certificate from the dropdowns, press *Assign*.
3. **Current Assignments**: shows every user with their assigned certs; individual certs can
   be removed with the × button.
4. **Transfer Certificate**: atomically moves a cert from one user to another in one step.
5. **Seed from Login Names**: one-click migration — auto-assigns each valid cert to the user
   whose login matches the certificate CN. Use this once when upgrading from a version without
   cert scoping.

#### TLS control channel

Choose `tls-crypt` or `tls-auth` under **OpenVPN Server > TLS control channel**, or set the line in `server.conf`. Client profiles follow the active line. After a change, existing clients need a newly downloaded profile.

#### PKI index permissions

The openvpn-ui container must be able to read `pki/index.txt`. In **rootless Docker** setups
the container process maps to a non-root host UID and the PKI files created by the OpenVPN
container (host root) are not world-readable by default.

The PKI files are owned by `root` with the group of the user that runs your Docker
daemon). The group has write but **no read** by default (`-w-`). Because the openvpn-ui
container process runs in the same group, Linux applies the group permission — and "others"
read access (added by a naive `chmod o+r`) is ignored whenever the process matches the
file's group.

The correct fix is to add **group read** (`g+r`) to the PKI files. The recommended approach
is a one-shot privileged init service in your `docker-compose.yml`:

```yaml
pki-chmod:
  image: busybox
  volumes:
    - /your/openvpn/data/pki:/pki
  command: sh -c "chmod -R g+rX /pki && echo 'PKI permissions fixed'"
  restart: "no"

openvpn-ui:
  # ...
  depends_on:
    pki-chmod:
      condition: service_completed_successfully
    # other existing depends_on entries ...
```

`chmod -R g+rX /pki` adds group read to all files and group execute to all directories
inside the PKI, covering `index.txt`, issued certs, CA cert, ta.key and private keys.

The service runs once at stack startup with actual root privileges and exits. Because
EasyRSA appends to `index.txt` rather than recreating it, the permissions survive normal
cert operations (generate, revoke, renew). Only a full `easyrsa init-pki` reset would
require another stack restart.

If you see `permission denied` in the container logs for `pki/index.txt`, apply it once
manually on the host:

```bash
sudo chmod -R g+rX /your/openvpn/data/pki
```

#### EasyRSA 3 compatibility note

EasyRSA 3 does not write a `name=` field into certificate DNs — only a `CN=` field.
OpenVPN-UI automatically falls back to the CN when the `name` field is absent, so
all cert names display and function correctly with both EasyRSA 2 and EasyRSA 3 PKIs.

---

### User Management
Starting from `v.0.9.2` OpenVPN UI has user management feature.

You can create and delete users with different privileges - Administrators or regular users:
* Administrators have full access to all pages and all certificates.
* Regular users see the Home page (connected clients table only — server statistics and system info are hidden), their own assigned Certificates, and their own log lines only. All destructive certificate operations (revoke, delete, renew) are admin-only.


<details>
      <summary>How to manage OpenVPN-UI Users</summary>

This functionality available via `"Users Profiles"` page:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ProfileAdmin.png" alt="Username > Profile" width="350" border="1" />


Then, if your user have enough privilegies you can Create new profile or manage profiles of other users:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ProfileCreate.png" alt="New OpenVPN UI Profile creation" width="600" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ProfileManage.png" alt="OpenVPN UI Profiles management" width="600" border="1" />

</details>

### Screenshots:

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Login.png" alt="OpenVPN-UI Login screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Home.png" alt="OpenVPN-UI Home screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Home-dark.png" alt="OpenVPN-UI Home screen in the dark theme" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Monitor.png" alt="OpenVPN-UI Monitor with active and recent sessions" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Certs.png" alt="OpenVPN-UI Certificates screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Create-Cert.png" alt="OpenVPN-UI Create Certificate screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Ranges.png" alt="OpenVPN-UI IP ranges screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Change-IP.png" alt="OpenVPN-UI Change the static IP screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Certs-Details-Expire.png" alt="OpenVPN-UI Expire Certificate details" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Certs-Details_OK.png" alt="OpenVPN-UI OK Certificate details" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-EasyRsaVars.png" alt="OpenVPN-UI EasyRSA vars screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-EasyRsaVars-View.png" alt="OpenVPN-UI EasyRSA vars config view screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Maintenance.png" alt="OpenVPN-UI Maintenance screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Signer.png" alt="OpenVPN-UI Maintenance screen with the CA key in a container of its own" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-SignerRemote.png" alt="OpenVPN-UI Home screen with the CA key on another machine" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-TwoFactor.png" alt="OpenVPN-UI two-factor authentication screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Server-config.png" alt="OpenVPN-UI Server Configuration screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Server-config-edit.png" alt="OpenVPN-UI Server Configuration edit screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ClientConf.png" alt="OpenVPN-UI Client Configuration screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Config.png" alt="OpenVPN-UI Configuration screen" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Profile.png" alt="OpenVPN-UI User Profile" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ProfileCreate.png" alt="New OpenVPN UI Profile creation" width="1000" border="1" />

<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-ProfileManage.png" alt="OpenVPN UI Profiles management" width="1000" border="1" />


<img src="https://github.com/OZON08/openvpn-ui/blob/main/docs/images/OpenVPN-UI-Logs.png" alt="OpenVPN-UI Logs screen" width="1000" border="1" />

## Contributing

Help is welcome. [CONTRIBUTING.md](CONTRIBUTING.md) shows how to start the development environment, run the tests and send a pull request. Report security problems as described in [SECURITY.md](SECURITY.md).

## Дякую and Kudos to the initiator of this project

Kudos to @adamwalach for development of the original [OpenVPN-WEB-UI](https://github.com/adamwalach/openvpn-web-ui) project which was used as solid foundation for OpenVPN UI.

<a href="https://www.buymeacoffee.com/ozon" target="_blank"><img src="https://cdn.buymeacoffee.com/buttons/v2/default-yellow.png" alt="Buy Me A Coffee" height="51" width="217"></a>
