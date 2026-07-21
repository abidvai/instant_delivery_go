CREATE DOMAIN geography AS text;
CREATE DOMAIN geometry AS text;

CREATE OR REPLACE FUNCTION ST_MakePoint(lon float8, lat float8) RETURNS text AS $$
BEGIN
    RETURN lon || ',' || lat;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION ST_SetSRID(geom text, srid int) RETURNS text AS $$
BEGIN
    RETURN geom;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION ST_Distance(geom1 text, geom2 text) RETURNS float8 AS $$
DECLARE
    lon1 float8; lat1 float8; lon2 float8; lat2 float8;
BEGIN
    -- Handle MakeLine case: "lon1,lat1;lon2,lat2"
    IF geom1 LIKE '%;%' THEN
        -- Just return distance to the first point of the line for simplicity in the mock
        lon1 := split_part(split_part(geom1, ';', 1), ',', 1)::float8;
        lat1 := split_part(split_part(geom1, ';', 1), ',', 2)::float8;
    ELSE
        lon1 := split_part(geom1, ',', 1)::float8;
        lat1 := split_part(geom1, ',', 2)::float8;
    END IF;
    
    lon2 := split_part(geom2, ',', 1)::float8;
    lat2 := split_part(geom2, ',', 2)::float8;
    
    -- Haversine formula
    RETURN 6371000 * 2 * ASIN(SQRT(
        POWER(SIN((lat2 - lat1) * PI()/180 / 2), 2) +
        COS(lat1 * PI()/180) * COS(lat2 * PI()/180) * POWER(SIN((lon2 - lon1) * PI()/180 / 2), 2)
    ));
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION ST_MakeLine(geom1 text, geom2 text) RETURNS text AS $$
BEGIN
    RETURN geom1 || ';' || geom2;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION ST_DWithin(geom1 text, geom2 text, dist float8) RETURNS boolean AS $$
BEGIN
    RETURN ST_Distance(geom1, geom2) <= dist;
END;
$$ LANGUAGE plpgsql;

ALTER TABLE riders ADD COLUMN IF NOT EXISTS current_location text;
