// Water every plant that's under 30% wet.
name:  "water-dry"
title: "Water the dry ones"
steps: [
	{call: "plant.list", as: "all"},
	{call: "list.where", with: {in: "$all.plants", field: "moisture", op: "<", value: 30}, as: "dry"},
	{each: "$dry.items", as: "p", do: [{call: "plant.water", with: id: "$p.id"}]},
]
