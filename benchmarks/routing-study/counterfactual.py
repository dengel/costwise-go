"""Exact joint distribution for 30 mini assignments among 40 saved ticket pairs."""
import csv
from collections import Counter
from pathlib import Path
from math import comb

with Path(__file__).with_name("observations.csv").open() as stream:
    observations = list(csv.DictReader(stream))

def by_task(run):
    return {r["task"]: r for r in observations if r["run"] == str(run)}

def cost(row):
    return int(row["cost_micro_usd"])

def correct(row):
    return int(row["expected"] == row["output"])

mini, nano, routed = (by_task(i) for i in (6, 8, 7))
assert mini.keys() == nano.keys() == routed.keys() and len(mini) == 40
# Begin with all mini. Each selected substitution sends one ticket to nano.
dp = [Counter() for _ in range(11)]
dp[0][sum(map(correct, mini.values())), sum(map(cost, mini.values()))] = 1
for task in sorted(mini):
    a, b = mini[task], nano[task]
    for k in range(10, 0, -1):
        for (score, price), count in dp[k - 1].items():
            dp[k][score + correct(b) - correct(a), price + cost(b) - cost(a)] += count
dist = dp[10]
total = sum(dist.values())
assert total == comb(40, 10)
scores, costs = Counter(), Counter()
for (score, price), count in dist.items():
    scores[score] += count
    costs[price] += count
def quantile(p):
    cumulative = 0
    for price in sorted(costs):
        cumulative += costs[price]
        if cumulative >= p * total:
            return price
for task, row in routed.items():
    fixed = mini[task] if row["category"] == "reasoning" else nano[task]
    assert (row["output"], cost(row)) == (fixed["output"], cost(fixed))
actual_cost = sum(map(cost, routed.values()))
print("assignments", total)
print("correct, probability", sorted((s, round(c / total, 5)) for s,c in scores.items()))
print("mean cost (micro-USD)", sum(p*c for p,c in costs.items()) / total)
print("cost min, central 95%, max", min(costs), quantile(.025), quantile(.975), max(costs))
matched = [(s, n) for (s,p),n in dist.items() if p == actual_cost]
print("exact-dollar subset: price, assignments, mean correct", actual_cost, sum(n for s,n in matched), sum(s*n for s,n in matched)/sum(n for s,n in matched))
print("repeat diagnostic")
for t in sorted(by_task(9)):
    repeats = [by_task(i)[t] for i in range(9,15)]
    print(t,[(model, [r["output"] for r in repeats if model in r["model"]]) for model in ("mini","nano")])
print("diagnostic cost (micro-USD)", sum(cost(r) for r in observations if int(r["run"]) >= 9))
