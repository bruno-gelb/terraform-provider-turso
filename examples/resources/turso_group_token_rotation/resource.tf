# Creating this invalidates every group token minted so far, for every
# database in the group. Bump rotation to do it again, and mint the
# replacement token after it in the same apply.
resource "turso_group_token_rotation" "default" {
  group    = "default"
  rotation = 1
}
