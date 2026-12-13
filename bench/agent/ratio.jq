def median:
  map(select(type == "number")) | sort | length as $n
  | if $n == 0 then null
    elif $n % 2 == 1 then .[$n/2|floor]
    else (.[$n/2-1] + .[$n/2]) / 2 end;
def lang: .t[0:1] | {g:"Go",p:"Python",s:"TS",m:"Markdown"}[.];
def metrics: ["calls","chars","in","out","wall","cost"];
def medians:
  group_by(.a) | map({key:.[0].a, value:(. as $runs
    | [metrics[] as $key | {key:$key,value:($runs|map(.[$key])|median)}] | from_entries)})
  | from_entries;
def geometric_mean:
  if length == 0 then null else (map(log)|add) / length | exp end;
def hundredths:
  if . == null then null else
    (. * 100 | round) as $cents
    | "\($cents / 100 | floor).\("0" + ($cents % 100 | tostring) | .[-2:])" | tonumber
  end;
def ratios($tasks; $num; $den):
  [metrics[] as $key | {key:$key, value:([$tasks[]
    | .[$num][$key] as $x | .[$den][$key] as $y
    | select($x > 0 and $y > 0) | $x / $y] | geometric_mean | hundredths)}] | from_entries;

group_by(lang) | map(
  . as $runs | (group_by(.t)|map(medians)) as $tasks
  | {lang:($runs[0]|lang), medians:($runs|medians),
     ratios:{"old/r":ratios($tasks;"old";"r"),"new/r":ratios($tasks;"new";"r"),
             "new/old":ratios($tasks;"new";"old")}}
)
