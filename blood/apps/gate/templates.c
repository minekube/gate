// The configs of `gate config`, taken into the program when it is built. #embed needs Clang 19.
#include <stdint.h>
#include <string.h>

static const char full[] = {
#embed "../../config.yml"
};
static const char minimal[] = {
#embed "templates/minimal.yml"
};
static const char simple[] = {
#embed "templates/simple.yml"
};
static const char lite[] = {
#embed "templates/lite.yml"
};
static const char bedrock[] = {
#embed "templates/bedrock.yml"
};

static const struct { const char *name, *text; size_t size; } all[] = {
    {"full", full, sizeof full}, {"minimal", minimal, sizeof minimal}, {"simple", simple, sizeof simple},
    {"lite", lite, sizeof lite}, {"bedrock", bedrock, sizeof bedrock},
};

// Copies the config called `name` to `out` and returns its size, 0 when there is none.
uint64_t gate_template(const char *name, size_t name_size, char *out, size_t out_size) {
    for (size_t i = 0; i < sizeof all / sizeof *all; i++) {
        if (strlen(all[i].name) != name_size || memcmp(all[i].name, name, name_size)) continue;
        if (all[i].size <= out_size) memcpy(out, all[i].text, all[i].size);
        return all[i].size;
    }
    return 0;
}
