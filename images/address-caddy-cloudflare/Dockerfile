# The address of a computer that searches documents for other people (kp search
# serve on): Caddy, a web server, which answers by https under a name such as
# search.example.org and passes the requests on to the search. Caddy gets the
# certificate for the name itself, from Let's Encrypt, which looks for its
# sign in the domain's DNS: a computer that the internet cannot reach gets
# one too. Caddy's own image cannot write to a DNS, so this one is built with
# the module for Cloudflare, as Caddy's makers describe it
# (https://hub.docker.com/_/caddy, "Adding custom Caddy modules"). Both images
# by their digests; the builder builds the version of Caddy it has in its tag.
FROM docker.io/library/caddy:2.11.9-builder@sha256:409a9e515de42fb07fda78ac23b0c37f75d6a039858c399cad3de5c1c97eeeeb AS builder
# no capability on the file: kingo-pod's container has none to give, and it
# opens port 443 because the computer's owner allowed that to all programs
ENV XCADDY_SETCAP=0
RUN xcaddy build --with github.com/caddy-dns/cloudflare@v0.2.4 --output /caddy
# a build without the module ships nothing
RUN /caddy list-modules | grep -x dns.providers.cloudflare

FROM docker.io/library/caddy:2.11.9@sha256:ba5419d52b77fc3e52d78418342ed27f009d9d36dbae790d12a5dfbbde1b4ab7
LABEL org.opencontainers.image.description="The address of a computer that searches documents for a team with kingo-pod: Caddy 2.11.9 with the module for Cloudflare's DNS, which gets the certificate for it."
COPY --from=builder /caddy /usr/bin/caddy
