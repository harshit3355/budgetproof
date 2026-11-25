# The binaries are built on the host by fixture/build.sh (static, CGO off), so
# these images are just the binary on scratch.
FROM scratch AS fake
COPY fixture/bin/fakeupstream /fakeupstream
EXPOSE 8080
ENTRYPOINT ["/fakeupstream"]

FROM scratch AS harness
COPY fixture/bin/budgetproof /budgetproof
ENTRYPOINT ["/budgetproof"]
