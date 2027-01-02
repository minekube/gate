FROM debian:bookworm-slim AS build
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates clang-19 curl git
ENV PATH=/usr/lib/llvm-19/bin:/root/.blood/bin:$PATH
RUN curl -fsSL https://blood-lang.org/install.sh | sh -s -- --version 0.0.30
WORKDIR /src
COPY . .
# Runs on any CPU. A build for x86-64-v3, Blood's default, is faster but needs AVX2.
ARG BLOOD_CPU=generic
RUN BLOOD_CPU=$BLOOD_CPU blood build gate.main -o /gate
RUN tools/licenses.sh > /licenses.txt

# With Java, which only Geyser's own jar needs.
FROM eclipse-temurin:25-jre AS jre
COPY --from=build /gate /usr/local/bin/gate
COPY --from=build /licenses.txt /usr/share/doc/gate/licenses.txt
ENV XDG_CACHE_HOME=/var/cache/gate
VOLUME ["/var/cache/gate"]
ENTRYPOINT ["gate"]

# The programs that Gate downloads for Bedrock and Via need glibc, so no Alpine.
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /gate /usr/local/bin/gate
COPY --from=build /licenses.txt /usr/share/doc/gate/licenses.txt
ENV XDG_CACHE_HOME=/var/cache/gate
VOLUME ["/var/cache/gate"]
ENTRYPOINT ["gate"]
