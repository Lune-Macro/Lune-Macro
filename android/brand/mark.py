from shapely.geometry import LineString, box
from shapely import affinity
import math, json
S = 48
def hooks(R=12.4, t=7.2, dx=7.5, a0=40, a1=318):
    g = 2*(R-t/2) - 2*dx
    arc = LineString([(32-dx+R*math.sin(math.radians(a)), 32-R*math.cos(math.radians(a))) for a in range(a0, a1+1)])
    a = arc.buffer(t/2, cap_style=1, quad_segs=S); b = affinity.rotate(a, 180, origin=(32, 32))
    r = lambda q: q.buffer(-.7, quad_segs=S).buffer(.7, quad_segs=S).simplify(.006)
    return r(a.difference(b.buffer(g, quad_segs=S).intersection(box(0, 0, 64, 32)))), r(b.difference(a.buffer(g, quad_segs=S).intersection(box(0, 32, 64, 64))))
def path(q):
    q = max(getattr(q, "geoms", [q]), key=lambda z: z.area)
    return "M"+"L".join(f"{x:.2f} {y:.2f}" for x, y in list(q.exterior.coords)[:-1])+"Z"
if __name__ == "__main__":
    a, b = hooks(); sa, sb = hooks(R=12.6, t=7.2, dx=7.3)
    json.dump({"a": path(a), "b": path(b), "small_a": path(sa), "small_b": path(sb)}, open("mark.json", "w"), indent=1)
    print(len(path(a)), a.bounds, b.bounds, a.distance(b), sa.distance(sb))
