# A tour of VisitorTrace

[Home](../README.md) · [简体中文](./tour.zh-CN.md) · [Run the demo](../README.md#quick-start)

Follow a visit from the dashboard to the map. The screenshots use simulated traffic.

## 1. Check that your site is collecting visits

Switch between pageviews and cumulative visitors on the dashboard to compare seven days of activity. The latest visit comes from retained records. Select the site name to open its analytics or go straight to the records for that site.

For a new installation, open a tracked page in a regular browser. If no record appears, check the collection switch, site ID, and allowed origin. VisitorTrace filters automated browsers.

## 2. Read the map and trend together

![Visitor Overview with a world map](./images/analytics-en.png)

The public overview opens on all history. Select **30 days** or **90 days** to update both charts. The city total includes every merged city, while the ranking lists up to 12. A zero on the timeline means no views were recorded that day.

Suppose one reader opens three articles on the same hostname. With the default one-day window, three successfully collected views produce 3 PV and 1 UV. A visit the following day adds another UV. Cumulative UV across multiple days can exceed the number of distinct people.

In Traffic Analytics, select 7 days and enable **Compare periods**. Dashed lines show the preceding seven days. Select a ranked item to open its records for the same local dates.

![Traffic Analytics with prior-period comparison](./images/traffic-en.png)

## 3. Find an individual visit

![Pageview records, search and filters in the console](./images/records-en.png)

Search for part of a path, city, or IP. Open **Advanced filters** to narrow the results by hostname, time, or device. The list uses the site time zone. The advanced time filters use UTC. The CSV export covers all matching rows.

**A visit appears in the list but has no marker.** Check location coverage in the administrator analytics view. A country can be known even when the city or its coordinates are missing. Coverage measures how often data is available, not its accuracy. Once a visit is recorded, reopening the read-only map refreshes the totals.

## 4. Configure location providers and map appearance

![Service, GeoIP, maintenance and account settings](./images/settings-en.png)

Choose location providers in **Administrator Settings**. For dimensions, colors, and labels, open the individual site's map preset. Check the interactive and image previews before saving.

<p align="center"><img src="./images/mobile-en.png" width="320" alt="Site sections and the visitor map on mobile"></p>

Bookmark a section to jump straight back to it. Switching sections preserves inputs on the current page. Save before refreshing or navigating away. With JavaScript disabled, all sections appear in sequence.

[Website integration and counting rules](./user-guide.md) · [Deployment and maintenance](./deployment.md)
